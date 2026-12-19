package namingx

import "testing"

func TestStyles(t *testing.T) {
	cases := []struct{ in, style, want string }{
		{"user_profile_image", "camel", "userProfileImage"},
		{"user_profile_image", "pascal", "UserProfileImage"},
		{"userProfileImage", "snake", "user_profile_image"},
		{"HTTPServer", "kebab", "http-server"},
		{"getUserById", "const", "GET_USER_BY_ID"},
		{"user-name.v2", "dot", "user.name.v2"},
	}
	for _, c := range cases {
		got, err := To(c.in, c.style)
		if err != nil {
			t.Fatalf("%s -> %s: %v", c.in, c.style, err)
		}
		if got != c.want {
			t.Errorf("%s -> %s: got %q want %q", c.in, c.style, got, c.want)
		}
	}
	if _, err := To("___", "snake"); err == nil {
		t.Fatal("empty should error")
	}
}

func TestUnknownStyleErrors(t *testing.T) {
	if _, err := To("user_name", "bogus"); err == nil {
		t.Fatal("unknown style should return an error instead of falling back to camel")
	}
}
