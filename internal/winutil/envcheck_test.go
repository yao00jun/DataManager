package winutil

import "testing"

func TestCheckEnvironment(t *testing.T) {
	res := CheckEnvironment()
	if res.SystemDir == "" {
		t.Fatal("expected non-empty SystemDir")
	}
	if res.VCDownloadURL == "" {
		t.Fatal("expected non-empty VCDownloadURL")
	}
	t.Logf("EnvCheck: VCRuntimeOK=%v Missing=%v WebView2OK=%v Ver=%s", res.VCRuntimeOK, res.MissingDLLs, res.WebView2OK, res.WebView2Version)
}
