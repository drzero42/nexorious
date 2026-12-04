package db

import "testing"

func TestServerVersion_Supported(t *testing.T) {
	cases := []struct {
		v    ServerVersion
		want bool
	}{
		{90624, false},
		{140025, false},
		{149999, false},
		{150000, true},
		{150020, true},
		{180001, true},
	}
	for _, c := range cases {
		if got := c.v.Supported(); got != c.want {
			t.Errorf("ServerVersion(%d).Supported() = %v, want %v", int(c.v), got, c.want)
		}
	}
}

func TestServerVersion_String(t *testing.T) {
	cases := map[ServerVersion]string{
		140025: "14.25",
		150000: "15.0",
		180001: "18.1",
		90624:  "9.6.24",
	}
	for v, want := range cases {
		if got := v.String(); got != want {
			t.Errorf("ServerVersion(%d).String() = %q, want %q", int(v), got, want)
		}
	}
}

func TestUnsupportedServerMessage(t *testing.T) {
	want := "the database server runs PostgreSQL 14.25, and Nexorious does not run on PostgreSQL 14 or older; " +
		"upgrade the server to PostgreSQL 15 or newer (see \"Deploying Nexorious\" in the admin guide)"
	if got := UnsupportedServerMessage(140025); got != want {
		t.Errorf("UnsupportedServerMessage(140025) =\n%s\nwant\n%s", got, want)
	}
}
