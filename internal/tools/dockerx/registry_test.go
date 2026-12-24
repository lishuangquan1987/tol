package dockerx

import (
	"strings"
	"testing"
)

func testDigest(ch byte) string {
	return "sha256:" + strings.Repeat(string(ch), 64)
}

func TestParseBearerChallenge(t *testing.T) {
	cases := []struct {
		name, header string
		want         RegistryBearer
		ok           bool
	}{
		{
			name:   "standard",
			header: `Bearer realm="https://docker.1ms.run/openapi/v1/auth/token",service="docker.1ms.run",scope="repository:library/golang:pull"`,
			want:   RegistryBearer{Realm: "https://docker.1ms.run/openapi/v1/auth/token", Service: "docker.1ms.run", Scope: "repository:library/golang:pull"},
			ok:     true,
		},
		{
			name:   "dao cloud with space after comma",
			header: `bearer realm="https://m.daocloud.io/auth/token", service="docker.m.daocloud.io", scope="repository:library/nginx:pull"`,
			want:   RegistryBearer{Realm: "https://m.daocloud.io/auth/token", Service: "docker.m.daocloud.io", Scope: "repository:library/nginx:pull"},
			ok:     true,
		},
		{
			name:   "unquoted values",
			header: `Bearer realm=https://mirror.example/token,service=mirror.example,scope=repository:a/b:pull`,
			want:   RegistryBearer{Realm: "https://mirror.example/token", Service: "mirror.example", Scope: "repository:a/b:pull"},
			ok:     true,
		},
		{name: "real credential response", header: "Bearer realm=https://auth.docker.io/token,service=registry.docker.io", want: RegistryBearer{Realm: "https://auth.docker.io/token", Service: "registry.docker.io"}, ok: true},
		{name: "basic is ignored", header: `Basic realm="Docker Registry"`},
		{name: "missing realm", header: `Bearer service="mirror.example",scope="repository:a/b:pull"`},
		{name: "empty realm", header: `Bearer realm=""`},
		{name: "unterminated quote", header: `Bearer realm="https://mirror.example/token`},
		{name: "empty header", header: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseBearerChallenge(tc.header)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("ParseBearerChallenge(%q) = %+v, %v; want %+v, %v", tc.header, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParseRegistryToken(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		ok               bool
	}{
		{name: "token", body: `{"token":"abc","expires_in":300}`, want: "abc", ok: true},
		{name: "access_token fallback", body: `{"access_token":"xyz"}`, want: "xyz", ok: true},
		{name: "token preferred", body: `{"token":"first","access_token":"second"}`, want: "first", ok: true},
		{name: "token whitespace", body: `{"token":"  trim-me  "}`, want: "trim-me", ok: true},
		{name: "empty", body: `{"token":"","access_token":"   "}`},
		{name: "invalid json", body: `{not json`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseRegistryToken([]byte(tc.body))
			if tc.ok {
				if err != nil || got != tc.want {
					t.Fatalf("ParseRegistryToken = %q, %v; want %q", got, err, tc.want)
				}
				return
			}
			if err == nil || got != "" {
				t.Fatalf("ParseRegistryToken = %q, %v; want error", got, err)
			}
			if strings.Contains(err.Error(), "abc") || strings.Contains(err.Error(), "trim-me") {
				t.Fatalf("error leaked token: %v", err)
			}
		})
	}
}

func TestParseRegistryManifestAndPick(t *testing.T) {
	amd64 := testDigest('a')
	arm64 := testDigest('b')
	attestation := testDigest('c')
	indexBody := `{"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[` +
		`{"digest":"sha256:short","platform":{"os":"linux","architecture":"amd64"}},` +
		`{"mediaType":"application/vnd.oci.image.index.v1+json","digest":"` + attestation + `","platform":{"os":"unknown","architecture":"unknown"}},` +
		`{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"` + arm64 + `","platform":{"os":"linux","architecture":"arm64"}},` +
		`{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"` + amd64 + `","platform":{"os":"linux","architecture":"amd64"}}` +
		`]}`
	index, err := ParseRegistryManifest([]byte(indexBody))
	if err != nil {
		t.Fatalf("parse index: %v", err)
	}
	d, ok := PickRegistryManifest(index, "amd64")
	if !ok || d.Digest != amd64 || d.Platform.Architecture != "amd64" {
		t.Fatalf("pick amd64 = %+v, %v; want %s", d, ok, amd64)
	}
	if d, ok := PickRegistryManifest(index, "riscv64"); !ok || d.Digest != arm64 {
		t.Fatalf("fallback arch = %+v, %v; want first non-unknown arm64", d, ok)
	}

	layerSmall, layerBig := testDigest('d'), testDigest('e')
	manifestBody := `{"mediaType":"application/vnd.oci.image.manifest.v1+json","layers":[` +
		`{"digest":"sha256:bad","size":999999},` +
		`{"digest":"` + layerSmall + `","size":1024},` +
		`{"digest":"` + layerBig + `","size":2048}]}`
	manifest, err := ParseRegistryManifest([]byte(manifestBody))
	if err != nil {
		t.Fatalf("parse image manifest: %v", err)
	}
	layer, ok := PickRegistryLayer(manifest)
	if !ok || layer.Digest != layerBig || layer.Size != 2048 {
		t.Fatalf("pick layer = %+v, %v; want largest valid layer", layer, ok)
	}
	if _, ok := PickRegistryManifest(index, ""); !ok {
		t.Fatal("empty arch should still use first non-unknown fallback")
	}
}

func TestParseRegistryManifestRejectsEmptyAndInvalid(t *testing.T) {
	for _, body := range []string{"", "{", `{}`, `{"mediaType":""}`} {
		if _, err := ParseRegistryManifest([]byte(body)); err == nil {
			t.Fatalf("ParseRegistryManifest(%q) unexpectedly succeeded", body)
		}
	}
	if _, ok := PickRegistryManifest(RegistryManifest{}, "amd64"); ok {
		t.Fatal("empty index should have no pick")
	}
	if _, ok := PickRegistryManifest(RegistryManifest{Manifests: []RegistryDescriptor{{Digest: testDigest('a'), Platform: RegistryPlatform{OS: "unknown", Architecture: "unknown"}}}}, "amd64"); ok {
		t.Fatal("unknown/unknown attestation should be skipped")
	}
	if _, ok := PickRegistryLayer(RegistryManifest{Layers: []RegistryDescriptor{{Digest: "sha256:bad", Size: 99}}}); ok {
		t.Fatal("invalid layer digest should be rejected")
	}
}
