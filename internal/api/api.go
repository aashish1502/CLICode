// Package api asks the CLICode server for problems. The server is described in
// its own repository, in openapi.yaml.
//
// Replies can gain fields at any time, and a field can be missing. Neither is an
// error here.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/aashish1502/clicode/internal/models"
)

// These are shown to the user as they are.
var (
	ErrUnreachable = errors.New("the server cannot be reached")
	ErrGone        = errors.New("the server no longer offers this problem")
	ErrFailed      = errors.New("the server could not answer")
)

const (
	pageSize = 1000     // the most the server allows
	maxReply = 32 << 20 // bytes
)

type Client struct{ base string }

// New takes the address of the server, such as https://api.example.com.
func New(address string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%q is not a web address", address)
	}
	return &Client{base: strings.TrimRight(u.String(), "/")}, nil
}

// Index returns the problems that changed after the cursor.
func (c *Client) Index(ctx context.Context, epoch string, cursor int64) (models.IndexPage, error) {
	q := url.Values{"limit": {strconv.Itoa(pageSize)}}
	if epoch != "" {
		q.Set("epoch", epoch)
		q.Set("cursor", strconv.FormatInt(cursor, 10))
	}
	var page models.IndexPage
	if err := c.get(ctx, "/v1/index?"+q.Encode(), &page); err != nil {
		return models.IndexPage{}, err
	}
	if page.Epoch == "" {
		return models.IndexPage{}, fmt.Errorf("%w: the index has no epoch", ErrFailed)
	}
	for i := range page.Problems {
		p := &page.Problems[i]
		cleanLine(&p.Title, &p.Difficulty, &p.Platform, &p.URL)
		cleanLines(p.Tags)
	}
	return page, nil
}

// Problem returns one full problem.
func (c *Client) Problem(ctx context.Context, id int) (*models.Download, error) {
	var d models.Download
	if err := c.get(ctx, "/v1/problems/"+strconv.Itoa(id), &d); err != nil {
		return nil, err
	}
	if d.ID != id || d.Title == "" || d.Description == "" {
		return nil, fmt.Errorf("%w: problem %d is incomplete", ErrFailed, id)
	}
	cleanLine(&d.Title, &d.Difficulty, &d.Platform)
	cleanLines(d.Tags)
	cleanLines(d.Constraints)
	clean(&d.Description)
	for i := range d.Examples {
		clean(&d.Examples[i].Input, &d.Examples[i].Output, &d.Examples[i].Explanation)
	}
	for i := range d.TestCases {
		clean(&d.TestCases[i].Input, &d.TestCases[i].ExpectedOutput)
	}
	for language, stub := range d.CodeStubs {
		clean(&stub)
		d.CodeStubs[language] = stub
	}
	d.Submissions = nil // not part of a problem, whatever a server says
	return &d, nil
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "clicode")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w (%v)", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone:
		return ErrGone
	default:
		return fmt.Errorf("%w (%s)", ErrFailed, resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxReply)).Decode(into); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w (%v)", ErrUnreachable, err)
		}
		return fmt.Errorf("%w (%v)", ErrFailed, err)
	}
	return nil
}

// clean removes control characters. Printed as they are, they could move the
// cursor or change the user's terminal.
func clean(texts ...*string) {
	for _, s := range texts {
		*s = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\n' && r != '\t' {
				return -1
			}
			return r
		}, *s)
	}
}

// cleanLine is for what the screens give a single line.
func cleanLine(texts ...*string) {
	clean(texts...)
	for _, s := range texts {
		*s = strings.Join(strings.Fields(*s), " ")
	}
}

func cleanLines(texts []string) {
	for i := range texts {
		cleanLine(&texts[i])
	}
}
