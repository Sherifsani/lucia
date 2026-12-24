package downloader

import "testing"

func TestExtractURL(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "plain command with youtube url",
			text: "/download https://www.youtube.com/watch?v=dQw4w9WgXcQ",
			want: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		},
		{
			name: "url with trailing punctuation",
			text: "check this out https://x.com/user/status/12345.",
			want: "https://x.com/user/status/12345",
		},
		{
			name: "no url present",
			text: "/download please",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractURL(tc.text); got != tc.want {
				t.Errorf("ExtractURL(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

func TestValidateURL(t *testing.T) {
	valid := []string{
		"https://www.youtube.com/watch?v=abc",
		"https://vm.tiktok.com/ZM12345/",
		"https://x.com/example/status/123",
		"https://www.facebook.com/watch/?v=123",
	}
	for _, u := range valid {
		if err := ValidateURL(u); err != nil {
			t.Errorf("ValidateURL(%q) unexpected error: %v", u, err)
		}
	}

	invalid := []string{
		"file:///etc/passwd",
		"ftp://example.com/video.mp4",
		"http://localhost:8080/secret",
		"http://127.0.0.1/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://192.168.1.1/router",
	}
	for _, u := range invalid {
		if err := ValidateURL(u); err == nil {
			t.Errorf("ValidateURL(%q) expected error, got nil", u)
		}
	}
}
