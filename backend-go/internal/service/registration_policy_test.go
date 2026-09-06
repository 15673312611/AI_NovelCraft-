package service

import "testing"

func TestValidateRegistrationEmail(t *testing.T) {
	tests := []struct {
		name    string
		email   string
		want    string
		wantErr bool
	}{
		{name: "qq", email: "Writer123@QQ.com", want: "writer123@qq.com"},
		{name: "163", email: "writer@163.com", want: "writer@163.com"},
		{name: "foxmail", email: "writer@foxmail.com", want: "writer@foxmail.com"},
		{name: "overseas", email: "writer@gmail.com", wantErr: true},
		{name: "custom domain", email: "writer@example.cn", wantErr: true},
		{name: "invalid", email: "writer@@qq.com", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := validateRegistrationEmail(test.email)
			if test.wantErr {
				if err == nil {
					t.Fatalf("validateRegistrationEmail(%q) succeeded, want error", test.email)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateRegistrationEmail(%q) failed: %v", test.email, err)
			}
			if got != test.want {
				t.Fatalf("validateRegistrationEmail(%q) = %q, want %q", test.email, got, test.want)
			}
		})
	}
}
