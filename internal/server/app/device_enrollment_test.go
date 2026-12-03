package app

import "testing"

func TestDeviceEnrollmentInput(t *testing.T) {
	good := DeviceEnrollmentInput{Name: "Servidor principal", StoreVersion: 1}
	negative, zero, positive := int32(-1), int32(0), int32(17)
	for _, value := range []*int32{&negative, &zero} {
		in := good
		in.SourceStore = value
		if validDeviceEnrollment(in) {
			t.Fatal("invalid source accepted")
		}
	}
	bound := good
	bound.SourceStore = &positive
	if !validDeviceEnrollment(bound) {
		t.Fatal("explicit source denied")
	}
	if !validDeviceEnrollment(good) {
		t.Fatal("valid registration denied")
	}
	for _, in := range []DeviceEnrollmentInput{{Name: "", StoreVersion: 1}, {Name: " servidor", StoreVersion: 1}, {Name: "servidor\n", StoreVersion: 1}, {Name: "Servidor", StoreVersion: 0}, {Name: "Servidor", StoreVersion: 1, CopyNetwork: true}} {
		if validDeviceEnrollment(in) {
			t.Fatal("invalid registration accepted")
		}
	}
}
func TestDeviceEnrollmentRejectsUntrustedProfileDestinations(t *testing.T) {
	s := &StoreCatalog{}
	for _, o := range []DeviceEnrollmentOptions{{Origin: "http://untrusted.invalid", DownloadURL: "https://downloads.invalid/setup.exe"}, {Origin: "https://api.invalid/extra", DownloadURL: "https://downloads.invalid/setup.exe"}, {Origin: "https://api.invalid", DownloadURL: "https://user:password@downloads.invalid/setup.exe"}, {Origin: "https://api.invalid", DownloadURL: "https://downloads.invalid/setup.exe?token=secret"}} {
		if _, e := s.WithDeviceEnrollments(o); e == nil {
			t.Fatal("untrusted setup destination")
		}
	}
	for _, download := range []string{"https://downloads.invalid/setup.exe", ""} {
		if _, e := s.WithDeviceEnrollments(DeviceEnrollmentOptions{Origin: "https://api.invalid", DownloadURL: download}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.WithDeviceEnrollments(DeviceEnrollmentOptions{DownloadURL: "https://downloads.invalid/setup.exe"}); e == nil {
		t.Fatal("distribution without enrollment origin accepted")
	}
}
