package cli

import "testing"

func TestIsStackReleaseTag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		tag  string
		want bool
	}{
		{tag: "stack-v1.2.3", want: true},
		{tag: "stack-v1.2.3-rc.1", want: true},
		{tag: "stack-dev-v1.2.3-rc.1", want: true},
		{tag: "bdagrig-v1.2.3", want: false},
		{tag: "v1.2.3", want: false},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.tag, func(t *testing.T) {
			t.Parallel()
			if got := isStackReleaseTag(tt.tag); got != tt.want {
				t.Fatalf("isStackReleaseTag(%q) = %v, want %v", tt.tag, got, tt.want)
			}
		})
	}
}

func TestCommunityReleaseRepository(t *testing.T) {
	for _, tc := range []struct{ setting, expected string }{
		{"", "bdag-community/bdag-stack-releases"},
		{"fixture/explicit", "fixture/explicit"},
	} {
		t.Setenv(stackReleaseRepoEnv, tc.setting)
		if got := stackReleaseRepo(); got != tc.expected {
			t.Fatalf("repository %q, expected %q", got, tc.expected)
		}
	}
}
