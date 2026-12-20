package composex

import "testing"

func TestDetectDirection(t *testing.T) {
	compose := "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - \"8080:80\""
	run := "docker run -d --name web -p 8080:80 -v /data:/data:ro nginx:alpine"
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"compose", compose, "to_run"},
		{"compose with version", "version: '3.8'\nservices:\n  web:\n    image: nginx", "to_run"},
		{"compose with name", "name: demo\nservices:\n  web:\n    image: nginx", "to_run"},
		{"run", run, "from_run"},
		{"run with leading comment", "# web service\n" + run, "from_run"},
		{"continuation run", "docker run -d \\\n  --name web \\\n  nginx:alpine", "from_run"},
		{"docker container run", "docker container run --rm alpine echo hi", "from_run"},
		{"leading blank lines", "\n\n  " + run, "from_run"},
		{"crlf compose", "services:\r\n  web:\r\n    image: nginx", "to_run"},
		{"unknown text", "hello world", ""},
		{"docker compose up", "docker compose up -d", ""},
		{"docker build", "docker build -t demo .", ""},
		{"docker ps", "docker ps -a", ""},
		{"docker container run with tab", "docker\tcontainer\trun --rm alpine", "from_run"},
		{"comment mentions docker run", "# docker run --rm alpine\nhello world", ""},
		{"empty", "   \n\t", ""},
		{"comments only", "# just a note\n# another", ""},
	}
	for _, c := range cases {
		if got := DetectDirection(c.src); got != c.want {
			t.Errorf("%s: DetectDirection() = %q, want %q", c.name, got, c.want)
		}
	}
}
