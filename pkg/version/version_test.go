package version

import "testing"

func TestGetPatchVersion(t *testing.T) {
	saved := gitVersion
	defer func() { gitVersion = saved }()

	tests := map[string]int{
		"1.3.2":       2,
		"1.3.4-dirty": 4,
		"1.3":         0, // used to panic
		"dev":         0,
	}
	for in, want := range tests {
		gitVersion = in
		if got := GetPatchVersion(); got != want {
			t.Errorf("GetPatchVersion(%q) = %d, want %d", in, got, want)
		}
	}
}
