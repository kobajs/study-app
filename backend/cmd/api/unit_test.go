package main

import "testing"

func TestDirectURL(t *testing.T) {
	const pooled = "postgresql://app:pw@ep-cool-1234-pooler.c-2.us-east-2.aws.neon.tech/neondb?sslmode=require"
	ok := map[string]string{
		"unset":     "",
		"neon pair": "postgresql://app:pw@ep-cool-1234.c-2.us-east-2.aws.neon.tech/neondb?sslmode=require",
	}
	for name, direct := range ok {
		got, err := directURL(pooled, direct)
		if err != nil || got != direct {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, direct)
		}
	}

	mismatched := map[string]string{
		"other endpoint": "postgresql://app:pw@ep-other-9999.c-2.us-east-2.aws.neon.tech/neondb",
		"other database": "postgresql://app:pw@ep-cool-1234.c-2.us-east-2.aws.neon.tech/otherdb",
		"other user":     "postgresql://admin:pw@ep-cool-1234.c-2.us-east-2.aws.neon.tech/neondb",
		"local":          "postgres://study:study@localhost:5433/study",
	}
	for name, direct := range mismatched {
		if _, err := directURL(pooled, direct); err == nil {
			t.Errorf("%s: want error", name)
		}
	}

	// A non-Neon DATABASE_URL with the same direct URL (no pooler) is fine.
	const local = "postgres://study:study@localhost:5433/study?sslmode=disable"
	if got, err := directURL(local, local); err != nil || got != local {
		t.Errorf("same local URL: got %q, %v", got, err)
	}
}
