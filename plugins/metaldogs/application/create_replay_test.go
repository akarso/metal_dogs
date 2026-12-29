package application_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
	"github.com/akarso/shopanda/plugins/metaldogs/testutil"
)

// clientToken is what the page mints: 32 bytes, base64url without padding.
func clientToken(fill byte) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat(string(rune(fill)), 32)))
}

func replayInput(tplID, uploadID, token string) application.CreateInput {
	return application.CreateInput{TemplateID: tplID, UploadID: uploadID, Texts: validTexts, TeeColour: tee("black"), OwnerToken: token}
}

func assertAttached(t *testing.T, err error) {
	t.Helper()
	var de *application.DesignError
	if !errors.As(err, &de) || de.Code != application.DesignErrUploadAlreadyAttached {
		t.Fatalf("want upload_already_attached, got %v", err)
	}
}

func TestCreate_ClientTokenIsStoredAsItsHash(t *testing.T) {
	t.Parallel()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	tok := clientToken('a')
	created, err := svc.Create(context.Background(), replayInput(tplID, uploadID, tok))
	if err != nil || created.OwnerToken != tok || created.Replayed {
		t.Fatalf("%+v err=%v", created, err)
	}
	d, _, _ := svc.Designs.GetByID(context.Background(), created.ID)
	raw, _ := base64.RawURLEncoding.DecodeString(tok)
	if sum := sha256.Sum256(raw); string(d.OwnerTokenHash) != string(sum[:]) {
		t.Fatal("stored hash is not SHA-256 of the token bytes")
	}
	if _, err := svc.Get(context.Background(), created.ID, tok); err != nil {
		t.Fatalf("token does not authorize: %v", err)
	}
}

func TestCreate_MalformedClientTokenIsBadRequest(t *testing.T) {
	t.Parallel()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	short := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	for _, tok := range []string{short, "not base64!", clientToken('a') + "=", strings.Repeat("A", 44)} {
		_, err := svc.Create(context.Background(), replayInput(tplID, uploadID, tok))
		var de *application.DesignError
		if !errors.As(err, &de) || de.Code != application.DesignErrBadRequest {
			t.Fatalf("token %q: err=%v", tok, err)
		}
	}
}

func TestCreate_RetryWithSameTokenAndInputsReturnsTheDesign(t *testing.T) {
	t.Parallel()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	tok := clientToken('a')
	first, err := svc.Create(context.Background(), replayInput(tplID, uploadID, tok))
	if err != nil {
		t.Fatal(err)
	}
	// "dog_name" written differently but equal once normalized: still the same request.
	in := replayInput(tplID, uploadID, tok)
	in.Texts = map[string]string{"dog_name": "  Burek ", "bottom_title": "kult ciemnej budy"}
	again, err := svc.Create(context.Background(), in)
	if err != nil || again.ID != first.ID || !again.Replayed || again.OwnerToken != tok {
		t.Fatalf("%+v err=%v", again, err)
	}
}

func TestCreate_RetryThatDiffersIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	withBlackPrompt(svc)
	tok := clientToken('a')
	if _, err := svc.Create(ctx, replayInput(tplID, uploadID, tok)); err != nil {
		t.Fatal(err)
	}
	otherText := replayInput(tplID, uploadID, tok)
	otherText.Texts = map[string]string{"dog_name": "Azor", "bottom_title": "Kult Ciemnej Budy"}
	_, err := svc.Create(ctx, otherText)
	assertAttached(t, err)
	otherTee := replayInput(tplID, uploadID, tok)
	otherTee.TeeColour = tee("white")
	_, err = svc.Create(ctx, otherTee)
	assertAttached(t, err)
	noTee := replayInput(tplID, uploadID, tok)
	noTee.TeeColour = nil
	_, err = svc.Create(ctx, noTee)
	assertAttached(t, err)
}

func TestCreate_RetryWithoutTheOwnersTokenIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	if _, err := svc.Create(ctx, replayInput(tplID, uploadID, clientToken('a'))); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(ctx, replayInput(tplID, uploadID, clientToken('b')))
	assertAttached(t, err)
	_, err = svc.Create(ctx, replayInput(tplID, uploadID, "")) // server-minted path: unchanged
	assertAttached(t, err)
}

func TestCreate_TokenOfAnotherDesignDoesNotReplayThisUpload(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadA := bottomTitleDesignSvc(t, domain.TextPolicy{})
	assets := svc.Assets.(*designAssetRepo)
	uploadB := "22222222-2222-4222-8222-2222222200bb"
	a := assets.byID[uploadA]
	a.ID = uploadB
	assets.byID[uploadB] = a
	// Design on upload B with someone else's token; the attacker holds a token for upload A only.
	if _, err := svc.Create(ctx, replayInput(tplID, uploadB, clientToken('v'))); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, replayInput(tplID, uploadA, clientToken('x'))); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(ctx, replayInput(tplID, uploadB, clientToken('x')))
	assertAttached(t, err)
}

func TestCreate_RetryOfAnExpiredDesignIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	tok := clientToken('a')
	if _, err := svc.Create(ctx, replayInput(tplID, uploadID, tok)); err != nil {
		t.Fatal(err)
	}
	svc.Clock.(*testutil.FakeClock).Advance(domain.DesignRetentionUnordered + time.Second)
	_, err := svc.Create(ctx, replayInput(tplID, uploadID, tok))
	assertAttached(t, err)
}

// racingRepo lets a concurrent create with the same token bind the upload between Create's
// asset lookup and its CreateBound, as two requests in flight would.
type racingRepo struct {
	*bindingDesignRepo
	race func()
}

func (r *racingRepo) CreateBound(ctx context.Context, d domain.Design, deleteAfter time.Time) error {
	if r.race != nil {
		race := r.race
		r.race = nil
		race()
		return ports.ErrAssetBindConflict
	}
	return r.bindingDesignRepo.CreateBound(ctx, d, deleteAfter)
}

func TestCreate_BindConflictFromARacingRetryReplays(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	tok := clientToken('a')
	repo := &racingRepo{bindingDesignRepo: svc.Designs.(*bindingDesignRepo)}
	svc.Designs = repo
	var winner application.DesignView
	repo.race = func() {
		var err error
		winner, err = svc.Create(ctx, replayInput(tplID, uploadID, tok))
		if err != nil {
			t.Errorf("racing create: %v", err)
		}
	}
	got, err := svc.Create(ctx, replayInput(tplID, uploadID, tok))
	if err != nil || got.ID != winner.ID || !got.Replayed {
		t.Fatalf("%+v winner=%s err=%v", got, winner.ID, err)
	}
}

// A replay answers a lost create, so its design is still the draft that create made. A design
// that moved on was reached with its id: something else holds the token, and a create must not
// hand it back as freshly saved.
func TestCreate_RetryOfADesignThatMovedOnIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	svc, tplID, uploadID := bottomTitleDesignSvc(t, domain.TextPolicy{})
	tok := clientToken('a')
	created, err := svc.Create(ctx, replayInput(tplID, uploadID, tok))
	if err != nil {
		t.Fatal(err)
	}
	mem := svc.Designs.(*bindingDesignRepo).designs
	for _, status := range []string{domain.DesignGenerating, domain.DesignPreviewReady, domain.DesignApproved} {
		mem.mu.Lock()
		d := mem.byID[created.ID]
		d.Status = status
		mem.byID[created.ID] = d
		mem.mu.Unlock()
		_, err = svc.Create(ctx, replayInput(tplID, uploadID, tok))
		assertAttached(t, err)
	}
}
