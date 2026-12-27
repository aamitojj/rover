package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hostpanel/prov"
)

func TestCloudHostValidators(t *testing.T) {
	for _, ref := range []string{"abcdefghijklmnopqrst", "abc-123", "a"} {
		if !validSupabaseRef(ref) {
			t.Errorf("ref %q should be valid", ref)
		}
	}
	for _, ref := range []string{"evil.example#", "evil.example/", "evil.example", "abc@evil", "ABC", "a b", "", strings.Repeat("a", 64), "abc?x", "abc\\x", "abc:443"} {
		if validSupabaseRef(ref) {
			t.Errorf("ref %q should be rejected", ref)
		}
	}
	for _, b := range []string{"my-backups", "rover.backups.2026", "abc", "a1b"} {
		if !validS3Bucket(b) {
			t.Errorf("bucket %q should be valid", b)
		}
	}
	for _, b := range []string{"evil.example#", "evil.example/", "Evil-Bucket", "ab", strings.Repeat("a", 64), "-abc", "abc-", "192.168.5.4", "a..b", "a.-b", "xn--abc", "abc-s3alias", "a b", "abc_def", ""} {
		if validS3Bucket(b) {
			t.Errorf("bucket %q should be rejected", b)
		}
	}
	for _, r := range []string{"us-east-1", "ap-south-1"} {
		if !validCloudRegion(r) {
			t.Errorf("region %q should be valid", r)
		}
	}
	for _, r := range []string{"evil.example#", "us-east-1/", "US-EAST-1", "us east 1", "", strings.Repeat("a", 33), "us-east-1.evil"} {
		if validCloudRegion(r) {
			t.Errorf("region %q should be rejected", r)
		}
	}
}

func saveTestIntegration(t *testing.T, provider string, cr map[string]string) string {
	t.Helper()
	enc, err := protectCred(cr)
	if err != nil {
		t.Fatal(err)
	}
	id := "int_" + provider
	if err := withConfig(func(c *Config) error {
		c.Integrations = append(c.Integrations, &Integration{ID: id, Provider: provider, Cred: enc})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSupabaseSyncRejectsCraftedProjectRef(t *testing.T) {
	isolate(t)
	sent := 0
	old := syncDo
	syncDo = func(req *http.Request) (*http.Response, error) {
		sent++
		return &http.Response{StatusCode: 201, Body: http.NoBody, Header: http.Header{}}, nil
	}
	t.Cleanup(func() { syncDo = old })

	for _, ref := range []string{"evil.example#", "evil.example/", "evil.example", "abc@evil.com"} {
		id := "int_" + strings.NewReplacer(".", "", "#", "", "/", "", "@", "").Replace(ref) + ref[:1]
		enc, _ := protectCred(map[string]string{"project_ref": ref, "service_role": "role-key"})
		_ = withConfig(func(c *Config) error {
			c.Integrations = append(c.Integrations, &Integration{ID: id, Provider: "supabase", Cred: enc})
			c.CloudSync = &SyncSettings{Enabled: true, Provider: "supabase", IntegrationID: id, DeviceID: "dev_test"}
			return nil
		})
		err := pushSync(context.Background(), ptrCfg(), []byte(`{"projects":[]}`))
		if err == nil || !strings.Contains(err.Error(), "project ref") {
			t.Errorf("ref %q: expected project ref error, got %v", ref, err)
		}
	}
	if sent != 0 {
		t.Fatalf("crafted refs must not send the service role key, sent=%d", sent)
	}

	id := saveTestIntegration(t, "supabase", map[string]string{"project_ref": "abcdefghijklmnopqrst", "service_role": "role-key"})
	_ = withConfig(func(c *Config) error {
		c.CloudSync = &SyncSettings{Enabled: true, Provider: "supabase", IntegrationID: id, DeviceID: "dev_test"}
		return nil
	})
	if err := pushSync(context.Background(), ptrCfg(), []byte(`{"projects":[]}`)); err != nil {
		t.Fatalf("valid ref should sync: %v", err)
	}
	if sent != 1 {
		t.Fatalf("valid ref should send once, sent=%d", sent)
	}
}

func TestCloudBackupRejectsCraftedHosts(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	local := filepath.Join(dir, "rover-backup-test.zip")
	if err := os.WriteFile(local, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	setBackup := func(dest, integ, bucket string) {
		_ = withConfig(func(c *Config) error {
			b := backupSettings(c)
			b.Destination, b.IntegrationID, b.Bucket = dest, integ, bucket
			c.Backup = &b
			return nil
		})
	}

	// S3: crafted bucket or region must fail before any request is built.
	awsID := saveTestIntegration(t, "aws", map[string]string{"access_key": "AKIAEXAMPLE", "secret_key": "secret", "region": "ap-south-1"})
	for _, bucket := range []string{"evil.example#", "evil.example/", "Evil", "192.168.5.4", "a..b"} {
		setBackup("s3", awsID, bucket)
		err := uploadBackupCloud(context.Background(), ptrCfg(), local)
		if err == nil || !strings.Contains(err.Error(), "bucket") {
			t.Errorf("bucket %q: expected bucket error, got %v", bucket, err)
		}
	}
	badRegion := saveTestIntegration(t, "aws2", map[string]string{"access_key": "AKIAEXAMPLE", "secret_key": "secret", "region": "evil.example#"})
	_ = withConfig(func(c *Config) error {
		for _, a := range c.Integrations {
			if a.ID == badRegion {
				a.Provider = "aws"
			}
		}
		return nil
	})
	setBackup("s3", badRegion, "my-backups")
	if err := uploadBackupCloud(context.Background(), ptrCfg(), local); err == nil || !strings.Contains(err.Error(), "region") {
		t.Errorf("crafted region: expected region error, got %v", err)
	}

	// Supabase storage: crafted project ref.
	for _, ref := range []string{"evil.example#", "evil.example/", "evil.example"} {
		id := saveTestIntegration(t, "sb"+ref, map[string]string{"project_ref": ref, "service_role": "role-key"})
		setBackup("supabase", id, "")
		err := uploadBackupCloud(context.Background(), ptrCfg(), local)
		if err == nil || !strings.Contains(err.Error(), "project ref") {
			t.Errorf("supabase ref %q: expected project ref error, got %v", ref, err)
		}
	}
}

func TestIntegrationSaveRejectsCraftedHostFields(t *testing.T) {
	isolate(t)
	mux := integMux()
	post := func(method, path string, body any) (int, string) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(b))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, ref := range []string{"evil.example#", "evil.example/", "ABCDEFGHIJ"} {
		code, body := post("POST", "/api/integrations", map[string]any{"provider": "supabase", "cred": map[string]string{"token": "sbp_x", "project_ref": ref, "service_role": "role"}})
		if code != 400 || !strings.Contains(body, "project ref") {
			t.Errorf("connect supabase ref %q: code=%d body=%s", ref, code, body)
		}
	}
	code, body := post("POST", "/api/integrations", map[string]any{"provider": "aws", "cred": map[string]string{"access_key": "AKIAEXAMPLE", "secret_key": "s", "region": "evil.example#"}})
	if code != 400 || !strings.Contains(body, "region") {
		t.Errorf("connect aws region: code=%d body=%s", code, body)
	}
	if n := len(snapshotConfig().Integrations); n != 0 {
		t.Fatalf("rejected accounts must not be saved, got %d", n)
	}

	id := saveTestIntegration(t, "supabase", map[string]string{"token": "sbp_x", "project_ref": "abcdefghijklmnopqrst"})
	code, body = post("POST", "/api/integrations/"+id, map[string]any{"cred": map[string]string{"token": "sbp_x", "project_ref": "evil.example/"}})
	if code != 400 || !strings.Contains(body, "project ref") {
		t.Errorf("edit supabase ref: code=%d body=%s", code, body)
	}
	awsID := saveTestIntegration(t, "aws", map[string]string{"access_key": "AKIAEXAMPLE", "secret_key": "s", "region": "ap-south-1"})
	code, body = post("POST", "/api/integrations/"+awsID, map[string]any{"cred": map[string]string{"access_key": "AKIAEXAMPLE", "secret_key": "s", "region": "ap-south-1/evil"}})
	if code != 400 || !strings.Contains(body, "region") {
		t.Errorf("edit aws region: code=%d body=%s", code, body)
	}
}

func TestSupabaseProviderRejectsCraftedProjectRef(t *testing.T) {
	if _, err := prov.SupabaseListTables(context.Background(), &prov.Transport{}, "evil.example#", "role"); err == nil || !strings.Contains(err.Error(), "project ref") {
		t.Errorf("expected project ref error, got %v", err)
	}
}

func TestCustomAIBaseCheck(t *testing.T) {
	allowed := []string{
		"https://api.example.com/v1",
		"HTTPS://api.example.com/v1",
		"http://localhost:11434/v1",
		"http://localhost./v1",
		"http://127.0.0.1:1234/v1",
		"http://[::1]:8080/v1",
		"http://10.0.0.5:8080/v1",
		"http://172.16.3.4/v1",
		"http://172.31.255.1/v1",
		"http://192.168.1.20:11434/v1",
	}
	rejected := []string{
		"http://10.evil.com/v1",
		"http://192.168.evil.com/v1",
		"http://127.evil.com/v1",
		"http://localhost.evil.com/v1",
		"http://api.example.com/v1",
		"http://172.15.0.1/v1",
		"http://172.32.0.1/v1",
		"http://8.8.8.8/v1",
		"http://[fd00::1]/v1",
		"http://localhost@evil.com/v1",
		"http://evil.com#@localhost",
		"ftp://localhost/v1",
		"localhost:11434",
		"",
	}
	for _, u := range allowed {
		if err := checkCustomBase(u); err != nil {
			t.Errorf("%q should be allowed: %v", u, err)
		}
	}
	for _, u := range rejected {
		if err := checkCustomBase(u); err == nil {
			t.Errorf("%q should be rejected", u)
		}
	}
	if !localAIBase("http://192.168.1.2/v1") || localAIBase("http://192.168.evil.com/v1") || !localAIBase("http://localhost:1") {
		t.Error("localAIBase misclassified an address")
	}
}

func TestCustomAISavedCraftedBaseRejectedOnUse(t *testing.T) {
	isolate(t)
	customID := "custom"
	if p, ok := providerByID(customID); !ok || !p.Custom {
		t.Fatal("custom AI provider missing")
	}
	save := func(base string) {
		_ = withConfig(func(c *Config) error {
			if c.AIConns == nil {
				c.AIConns = map[string]*AIConn{}
			}
			c.AIConns[customID] = &AIConn{BaseURL: base, Model: "m"}
			return nil
		})
	}
	save("http://10.evil.com/v1")
	if _, err := resolveTarget(context.Background(), customID, ""); err == nil || !strings.Contains(err.Error(), "https://") {
		t.Errorf("saved crafted base should be refused on use, got %v", err)
	}
	save("http://192.168.1.5:11434/v1")
	tg, err := resolveTarget(context.Background(), customID, "")
	if err != nil {
		t.Fatalf("home network base should work: %v", err)
	}
	if tg.Cloud {
		t.Error("home network base should not be marked cloud")
	}
}
