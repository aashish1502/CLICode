package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func serve(t *testing.T, status int, body string) (*Client, *string) {
	t.Helper()
	asked := new(string)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = r.URL.String()
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	c, err := New(s.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	return c, asked
}

func TestRepliesCanHaveMoreOrLessThanExpected(t *testing.T) {
	c, asked := serve(t, 200, `{"epoch": "e", "cursor": 7, "new": {"a": 1}, "problems": [{"id": 3, "version": 7, "new": []}]}`)
	page, err := c.Index(context.Background(), "", 0)
	if err != nil || page.Cursor != 7 || len(page.Problems) != 1 || page.Problems[0].ID != 3 {
		t.Errorf("%+v, %v", page, err)
	}
	if *asked != "/v1/index?limit=1000" {
		t.Errorf("asked for %s", *asked)
	}
	c.Index(context.Background(), "e f", 7)
	if *asked != "/v1/index?cursor=7&epoch=e+f&limit=1000" {
		t.Errorf("asked for %s", *asked)
	}

	c, asked = serve(t, 200, `{"id": 3, "title": "T", "description": "d", "new": 1}`)
	if p, err := c.Problem(context.Background(), 3); err != nil || p.Title != "T" || *asked != "/v1/problems/3" {
		t.Errorf("%+v, %v from %s", p, err, *asked)
	}
}

func TestTextCannotControlTheTerminal(t *testing.T) {
	c, _ := serve(t, 200, `{"id": 1, "title": "a\u001b[2J\nb", "description": "one\n\ttwo\u0007\u009b", "tags": ["x\ry"],
		"codeStubs": {"go": "f\u001b\n"}, "testCases": [{"input": "1\u0000\n2"}], "submissions": [{"id": "fake"}]}`)
	p, err := c.Problem(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "a[2J b" || p.Description != "one\n\ttwo" || p.Tags[0] != "xy" || p.CodeStubs["go"] != "f\n" ||
		p.TestCases[0].Input != "1\n2" || p.Submissions != nil {
		t.Errorf("%+v", p)
	}
}

func TestErrors(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   string
		want   error
	}{
		{404, `{}`, ErrGone},
		{410, `{}`, ErrGone},
		{500, `{}`, ErrFailed},
		{200, `<html>`, ErrFailed},
		{200, `{"id": 2, "title": "another", "description": "d"}`, ErrFailed},
		{200, `{"id": 1, "title": "no text"}`, ErrFailed},
	} {
		c, _ := serve(t, tt.status, tt.body)
		if _, err := c.Problem(context.Background(), 1); !errors.Is(err, tt.want) {
			t.Errorf("%d %s: %v, want %v", tt.status, tt.body, err, tt.want)
		}
	}

	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	c, _ := New(slow.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Index(ctx, "", 0); !errors.Is(err, ErrUnreachable) {
		t.Errorf("a slow server: %v", err)
	}
	for _, address := range []string{"example.com", "ftp://example.com", "http://", "://"} {
		if _, err := New(address); err == nil {
			t.Errorf("%q was accepted", address)
		}
	}
}
