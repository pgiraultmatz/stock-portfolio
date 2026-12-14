package models

// ETFLabel is shared by the rotation table and the digest. Diversified funds
// retain their index name instead of inheriting a single sector.
func ETFLabel(ticker string) string {
	labels := map[string]string{
		"SPY": "S&P 500", "VOO": "S&P 500", "QQQ": "Nasdaq 100", "SOXX": "Semi-conducteurs", "^SOX": "Semi-conducteurs",
		"DRAM": "Mémoire", "XLE": "Énergie", "XLV": "Santé", "WHEA.SW": "Santé mondiale",
		"XLP": "Consommation courante", "XLB": "Matériaux", "XLI": "Industrie", "XLU": "Services publics",
		"XLY": "Consommation discrétionnaire", "XLC": "Communication", "XLRE": "Immobilier",
		"XLK": "Technologie", "MCHI": "Chine", "IBIT": "Bitcoin", "XLF": "Finance",
	}
	return labels[ticker]
}
