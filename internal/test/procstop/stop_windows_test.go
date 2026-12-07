package procstop

import "testing"

const missingGroupID = 0x7ffffff0

func TestSendBreak_MissingGroup_Fails(t *testing.T) {
	if err := sendBreak(missingGroupID); err == nil {
		t.Error("sendBreak to a missing process group = nil, want an error")
	}
}
