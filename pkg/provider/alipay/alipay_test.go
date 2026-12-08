package alipay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/deb-sig/double-entry-generator/v2/pkg/ir"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestAlipayConfigIsNotSerialized(t *testing.T) {
	provider := New()
	provider.Config = &Config{KeepRefundRecords: true}

	data, err := json.Marshal(provider)
	if err != nil {
		t.Fatalf("marshal provider: %v", err)
	}
	if strings.Contains(string(data), "keepRefundRecords") {
		t.Fatal("expected runtime config to be excluded from provider JSON")
	}
}

func TestPostProcessRemovesMatchedRefundPairByDefault(t *testing.T) {
	provider := New()
	processed := provider.postProcess(refundPairIR())

	if got := len(processed.Orders); got != 0 {
		t.Fatalf("expected matched refund pair to be removed, got %d orders", got)
	}
}

func TestPostProcessKeepsMatchedRefundPairWhenConfigured(t *testing.T) {
	provider := New()
	provider.Config = &Config{KeepRefundRecords: true}
	processed := provider.postProcess(refundPairIR())

	if got := len(processed.Orders); got != 2 {
		t.Fatalf("expected matched refund pair to be kept, got %d orders", got)
	}
}

func TestPostProcessKeepsPartialRefund(t *testing.T) {
	provider := New()
	processed := provider.postProcess(&ir.IR{Orders: []ir.Order{
		refundOrder("order-1-refund", 10),
		originalOrder("order-1", 20),
	}})

	if got := len(processed.Orders); got != 2 {
		t.Fatalf("expected partial refund pair to remain, got %d orders", got)
	}
}

func TestPostProcessClosedNonIncomeExpenseRemainsIndependent(t *testing.T) {
	provider := New()
	provider.Config = &Config{KeepRefundRecords: true}
	processed := provider.postProcess(&ir.IR{Orders: []ir.Order{
		refundOrder("order-1-refund", 10),
		originalOrder("order-1", 10),
		{
			Metadata: map[string]string{
				"status":  "交易关闭",
				"type":    "不计收支",
				"orderId": "closed-1",
			},
		},
	}})

	if got := len(processed.Orders); got != 2 {
		t.Fatalf("expected only closed transaction to be removed, got %d orders", got)
	}
}

func refundPairIR() *ir.IR {
	return &ir.IR{Orders: []ir.Order{
		refundOrder("order-1-refund", 10),
		originalOrder("order-1", 10),
	}}
}

func refundOrder(orderID string, money float64) ir.Order {
	return ir.Order{
		Money:    money,
		Category: "退款",
		Type:     ir.TypeSend,
		Metadata: map[string]string{"status": "退款成功", "orderId": orderID},
	}
}

func originalOrder(orderID string, money float64) ir.Order {
	return ir.Order{
		Money:    money,
		Metadata: map[string]string{"status": "交易成功", "orderId": orderID},
	}
}

// A bill whose preamble is one note line shorter than the 22 lines the
// parser used to skip must still have all of its records imported.
func TestTranslateBillWithShorterPreamble(t *testing.T) {
	raw, err := os.ReadFile("../../../example/alipay/example-alipay-records.csv")
	if err != nil {
		t.Fatal(err)
	}
	utf8Bytes, err := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(utf8Bytes), "\n")
	var kept []string
	for _, l := range lines {
		if strings.HasPrefix(l, "9.本明细仅供个人对账使用") || strings.HasPrefix(l, "8.本明细仅展示") {
			continue
		}
		kept = append(kept, l)
	}
	if len(kept) != len(lines)-1 && len(kept) != len(lines)-2 {
		t.Fatalf("unexpected fixture shape: %d -> %d lines", len(lines), len(kept))
	}
	count := func(body string) int {
		gbk, err := simplifiedchinese.GBK.NewEncoder().String(body)
		if err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(t.TempDir(), "bill.csv")
		if err := os.WriteFile(f, []byte(gbk), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := New().Translate(f)
		if err != nil {
			t.Fatalf("translate: %v", err)
		}
		return len(got.Orders)
	}
	full := count(string(utf8Bytes))
	short := count(strings.Join(kept, "\n"))
	if full == 0 || short != full {
		t.Fatalf("orders with full preamble = %d, with shorter preamble = %d", full, short)
	}
}
