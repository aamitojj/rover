package main

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

// Checks for values that end up inside a hostname. Without them a crafted
// project ref, bucket or region such as "evil.example#" or "evil.example/"
// would send the service-role key or a signed backup to another host.

var (
	supabaseRefRe = regexp.MustCompile(`^[a-z0-9-]{1,63}$`)
	cloudRegionRe = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)
	s3BucketRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
)

func validSupabaseRef(ref string) bool {
	return supabaseRefRe.MatchString(ref)
}

func validCloudRegion(region string) bool {
	return cloudRegionRe.MatchString(region)
}

// validS3Bucket follows the AWS general purpose bucket naming rules.
func validS3Bucket(b string) bool {
	if len(b) < 3 || len(b) > 63 || !s3BucketRe.MatchString(b) {
		return false
	}
	if strings.Contains(b, "..") || strings.Contains(b, ".-") || strings.Contains(b, "-.") {
		return false
	}
	if net.ParseIP(b) != nil { // looks like an IP address, e.g. 192.168.5.4
		return false
	}
	for _, p := range []string{"xn--", "sthree-", "amzn-s3-demo-"} {
		if strings.HasPrefix(b, p) {
			return false
		}
	}
	for _, s := range []string{"-s3alias", "--ol-s3", ".mrap", "--x-s3", "--table-s3"} {
		if strings.HasSuffix(b, s) {
			return false
		}
	}
	return true
}

func checkSupabaseRef(ref string) error {
	if !validSupabaseRef(ref) {
		return fmt.Errorf("the Supabase project ref may only contain lowercase letters, digits and hyphens (up to 63 characters); copy it from the project's URL")
	}
	return nil
}

func checkCloudRegion(region string) error {
	if !validCloudRegion(region) {
		return fmt.Errorf("the AWS region may only contain lowercase letters, digits and hyphens, like ap-south-1")
	}
	return nil
}

func checkS3Bucket(b string) error {
	if !validS3Bucket(b) {
		return fmt.Errorf("the S3 bucket name is not valid: use 3-63 lowercase letters, digits, dots or hyphens, starting and ending with a letter or digit")
	}
	return nil
}

// checkIntegrationHostFields validates host-forming fields when an account is
// saved in the Integration Centre. Empty optional fields are allowed.
func checkIntegrationHostFields(provider string, cr map[string]string) error {
	switch provider {
	case "supabase":
		if ref := strings.TrimSpace(cr["project_ref"]); ref != "" {
			return checkSupabaseRef(ref)
		}
	case "aws":
		if region := strings.TrimSpace(cr["region"]); region != "" {
			return checkCloudRegion(region)
		}
	}
	return nil
}
