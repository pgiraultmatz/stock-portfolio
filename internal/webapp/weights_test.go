package webapp

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"stock-portfolio/internal/models"
)

func TestStockWeightRoundTrip(t *testing.T) {
	var s Stock
	if err := json.Unmarshal([]byte(`{"ticker":"TEST","inPortfolio":true,"weightPct":10.25,"maxWeightPct":8}`), &s); err != nil {
		t.Fatal(err)
	}
	item, err := stockItem("USER#TEST", s)
	if err != nil {
		t.Fatal(err)
	}
	var restored Stock
	if err = attributevalue.UnmarshalMap(item, &restored); err != nil {
		t.Fatal(err)
	}
	for _, st := range []Stock{s, restored} {
		b, err := json.Marshal(st)
		if err != nil {
			t.Fatal(err)
		}
		var holding models.Stock
		if err = json.Unmarshal(b, &holding); err != nil {
			t.Fatal(err)
		}
		if holding.InPortfolio == nil || !holding.AboveWeightLimit() || holding.WeightPct != 10.25 || holding.MaxWeightPct != 8 {
			t.Fatal(holding)
		}
	}
}

func TestInvalidWeightsRejectedBeforeWrite(t *testing.T) {
	server := &Server{}
	for _, data := range []string{`{"ticker":"TEST","weightPct":100.01}`, `{"ticker":"TEST","maxWeightPct":-1}`} {
		w := httptest.NewRecorder()
		server.postStock(w, httptest.NewRequest("POST", "/api/stocks", strings.NewReader(data)))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
		w = httptest.NewRecorder()
		server.putStocks(w, httptest.NewRequest("PUT", "/api/stocks", strings.NewReader("["+data+"]")))
		if w.Code != 400 {
			t.Fatal(w.Code)
		}
	}
}
