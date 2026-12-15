package shell

import (
	"context"
	"testing"

	"onepage-office/internal/core/kind"
)

func TestPPTLastViewClosesSpeechAndCapture(t *testing.T) {
	first, second := newTestShell(t, kind.PPT), newTestShell(t, kind.Home)
	tab := first.ws.Active()
	v := testPresentation(t)
	tab.Payload = v
	if !second.ws.Share(tab) {
		t.Fatal("could not attach the second view")
	}

	speech, stopSpeech := context.WithCancel(t.Context())
	defer stopSpeech()
	capture, stopCapture := context.WithCancel(t.Context())
	defer stopCapture()
	v.review.speech.cancel = stopSpeech
	v.screenCapture.cancel = stopCapture

	first.close(tab.ID)
	if speech.Err() != nil || capture.Err() != nil {
		t.Fatal("closing one view stopped the shared tasks")
	}

	second.close(tab.ID)
	if speech.Err() == nil || capture.Err() == nil {
		t.Fatalf("closing the last view left speech=%v, capture=%v", speech.Err(), capture.Err())
	}
}
