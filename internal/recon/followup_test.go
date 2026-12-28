package recon

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestFollowUpMessage(t *testing.T) {
	d := day(2025, time.July, 15)
	books := []Invoice{
		inv(SourceBooks, "27AAPFU0939F1ZV", "INV/003/25-26", d, 80000, 14400, 0, 0, 0),
		inv(SourceBooks, "27AAPFU0939F1ZV", "INV/004/25-26", day(2025, time.July, 28), 100000, 18000, 0, 0, 0),
	}
	for i := range books {
		books[i].SupplierName = "Sundar Metals"
	}
	res := Reconcile(nil, books, DefaultOptions())
	msg := FollowUpMessage(res.Suppliers[0], MessageContext{
		BusinessName: "Nagarjuna Fabricators",
		ContactLine:  "accounts@example.in",
		PeriodText:   "September 2025",
	})

	for _, want := range []string{
		"Sundar Metals",
		"27AAPFU0939F1ZV",
		"INV/003/25-26",
		"INV/004/25-26",
		"15-07-2025",
		"28-07-2025",
		"32,400.00", // the tax at risk, grouped the Indian way
		"September 2025",
		"GSTR-1",
		"GSTR-2B",
		"Nagarjuna Fabricators",
		"accounts@example.in",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("the message does not mention %q:\n%s", want, msg)
		}
	}
	if !strings.Contains(msg, "1. Invoice INV/003/25-26") || !strings.Contains(msg, "2. Invoice INV/004/25-26") {
		t.Errorf("the invoices should be listed and numbered:\n%s", msg)
	}
	if !strings.Contains(msg, "The 2 invoices below do not appear") {
		t.Errorf("the plural reading is wrong:\n%s", msg)
	}
}

func TestFollowUpMessageForOneInvoiceReadsAsSingular(t *testing.T) {
	d := day(2025, time.July, 15)
	res := Reconcile(nil, []Invoice{inv(SourceBooks, "27AAPFU0939F1ZV", "A-1", d, 10000, 1800, 0, 0, 0)}, DefaultOptions())
	msg := FollowUpMessage(res.Suppliers[0], MessageContext{})

	if !strings.Contains(msg, "The invoice below does not appear") {
		t.Errorf("the singular reading is wrong:\n%s", msg)
	}
	if strings.Contains(msg, "invoices below") {
		t.Errorf("one invoice should not be written as several:\n%s", msg)
	}
	if !strings.Contains(msg, "Dear Sir or Madam") {
		t.Errorf("with no supplier name the greeting should still work:\n%s", msg)
	}
	if strings.Contains(msg, " for \n") || strings.Contains(msg, "for ,") {
		t.Errorf("with no period given the sentence should close cleanly:\n%s", msg)
	}
	if strings.Contains(msg, "1,800.00") == false {
		t.Errorf("the amount at risk is missing:\n%s", msg)
	}
	if !strings.Contains(msg, "whether it was reported") {
		t.Errorf("the request should read as singular too:\n%s", msg)
	}
}

// The tool writes the message; the business sends it. Nothing in the text may
// look like an automatic notice from a system the supplier does not know.
func TestFollowUpMessageIsPlainTextWithNoLinks(t *testing.T) {
	d := day(2025, time.July, 15)
	res := Reconcile(nil, []Invoice{inv(SourceBooks, "27AAPFU0939F1ZV", "A-1", d, 10000, 1800, 0, 0, 0)}, DefaultOptions())
	msg := FollowUpMessage(res.Suppliers[0], MessageContext{BusinessName: "Acme"})

	for _, forbidden := range []string{"http://", "https://", "<", ">", "unsubscribe"} {
		if strings.Contains(strings.ToLower(msg), forbidden) {
			t.Errorf("the message should be plain text with no %q:\n%s", forbidden, msg)
		}
	}
	if !strings.HasPrefix(msg, "Subject:") {
		t.Errorf("the message should open with a subject line the user can paste into email:\n%s", msg)
	}
	if !strings.HasSuffix(msg, "Acme\n") {
		t.Errorf("the message should end with the sender's own name:\n%s", msg)
	}
}

func TestFollowUpMessageOmitsEmptyContext(t *testing.T) {
	d := day(2025, time.July, 15)
	res := Reconcile(nil, []Invoice{inv(SourceBooks, "27AAPFU0939F1ZV", "A-1", d, 10000, 1800, 0, 0, 0)}, DefaultOptions())
	msg := FollowUpMessage(res.Suppliers[0], MessageContext{BusinessName: "  ", ContactLine: "  ", PeriodText: " "})

	if strings.Contains(msg, "for  ") {
		t.Errorf("an empty period left a gap in the sentence:\n%s", msg)
	}
	if !strings.HasSuffix(msg, "Thank you,\n") {
		t.Errorf("with nothing to sign off with the message should simply end:\n%s", msg)
	}
}

func TestAllFollowUpMessages(t *testing.T) {
	d := day(2025, time.July, 15)
	books := []Invoice{
		inv(SourceBooks, "27AAPFU0939F1ZV", "A-1", d, 100000, 18000, 0, 0, 0),
		inv(SourceBooks, "29AABCU9603R1ZM", "B-1", d, 10000, 0, 900, 900, 0),
	}
	res := Reconcile(nil, books, DefaultOptions())
	all := AllFollowUpMessages(res, MessageContext{BusinessName: "Acme"})

	if strings.Count(all, "Subject:") != 2 {
		t.Errorf("want one message per supplier, got %d:\n%s", strings.Count(all, "Subject:"), all)
	}
	if !strings.Contains(all, "27AAPFU0939F1ZV") || !strings.Contains(all, "29AABCU9603R1ZM") {
		t.Error("both suppliers should appear")
	}
	// Largest amount first, as in the rollup.
	if strings.Index(all, "27AAPFU0939F1ZV") > strings.Index(all, "29AABCU9603R1ZM") {
		t.Error("the supplier with more at risk should come first")
	}
	// Since IMS, a missing invoice may be one the user marked Pending or
	// Rejected: the file opens with that check, addressed to the user, and no
	// message asks the supplier to report an invoice twice.
	if !strings.HasPrefix(all, "NOTE FOR YOU, NOT FOR THE SUPPLIER:") || !strings.Contains(all, "IMS dashboard") || strings.Index(all, "IMS dashboard") > strings.Index(all, "Subject:") {
		t.Errorf("the IMS check must come before the first message:\n%s", all)
	}
	if strings.Count(all, "please do not report it again") != 2 {
		t.Error("each supplier message must say not to report an already-reported invoice again")
	}
}

func TestAllFollowUpMessagesWhenNothingIsMissing(t *testing.T) {
	got := AllFollowUpMessages(Reconcile(nil, nil, DefaultOptions()), MessageContext{})
	if !strings.Contains(got, "nothing to follow up") {
		t.Errorf("with nothing at risk the text should say so, got %q", got)
	}
	if strings.Contains(got, "Subject:") {
		t.Error("there should be no message to send")
	}
}

// The IMS check applies only to a GSTR-2B for October 2024 or later, and a
// Rejected invoice whose GSTR-3B is filed can no longer be changed in IMS, so
// the supplier must report it again (GST portal IMS FAQ). The page and the
// category note carry the same wording as the download.
func TestIMSNoteStatesWhenItAppliesAndTheRejectedException(t *testing.T) {
	for _, want := range []string{"October 2024 or later", "already filed", "GSTR-1A"} {
		if !strings.Contains(IMSCheckFirst, want) {
			t.Errorf("IMSCheckFirst lacks %q: %s", want, IMSCheckFirst)
		}
	}
	page, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), IMSCheckFirst) {
		t.Error("web/index.html must show the same IMS note as the download")
	}
	js, err := os.ReadFile("../../web/assets/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), "for a GSTR-2B for October 2024 or later") {
		t.Error("the at-risk category note must say IMS applies from the October 2024 GSTR-2B")
	}
}

// The app screen, not only the README, must say the layout of IMS-rejected
// records in the JSON was not checked, since such records inside docdata.b2b
// would be counted as credit.
func TestPageStatesRejectedLayoutUnchecked(t *testing.T) {
	page, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "has not been checked") || !strings.Contains(string(page), "ITC Rejected") {
		t.Error("web/index.html must state that the ITC Rejected layout has not been checked")
	}
}
