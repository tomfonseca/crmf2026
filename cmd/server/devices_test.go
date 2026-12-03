package main

import "testing"

func TestDeviceEnrollmentOptionsSeparateManualSetupFromDistribution(t *testing.T) {
	for _, tc := range []struct {
		origin, download string
		enabled, invalid bool
	}{
		{"", "", false, false},
		{"https://api.synthetic.invalid", "", true, false},
		{"https://api.synthetic.invalid", "https://setup.synthetic.invalid/setup.exe", true, false},
		{"", "https://setup.synthetic.invalid/setup.exe", false, true},
	} {
		options, err := deviceEnrollmentOptions(func(key string) string {
			if key == "CRMF_DEVICE_SETUP_ORIGIN" {
				return tc.origin
			}
			if key == "CRMF_DEVICE_SETUP_DOWNLOAD_URL" {
				return tc.download
			}
			return ""
		})
		if (err != nil) != tc.invalid || (options != nil) != tc.enabled {
			t.Fatal("manual enrollment configuration disagrees")
		}
		if options != nil && (options.Origin != tc.origin || options.DownloadURL != tc.download) {
			t.Fatal("destination changed")
		}
	}
}
