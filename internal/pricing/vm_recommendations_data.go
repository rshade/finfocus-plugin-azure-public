package pricing

import (
	"slices"
	"strings"
	"time"
)

const (
	vmRetirementsSourceURL = "https://learn.microsoft.com/azure/virtual-machines/sizes/lifecycle/" +
		"retirements-and-capacity-restrictions"
	vmRetirementsReadDate = "2026-12-25"

	vmSeriesM192v2 = "M192v2"
	vmSeriesAv2    = "Av2"
	vmSeriesDv3    = "Dv3"
	vmSeriesDsv3   = "Dsv3"
	vmSeriesEv3    = "Ev3"
	vmSeriesEsv3   = "Esv3"
	vmSeriesNCv3   = "NCv3"
	vmSeriesDCsv2  = "DCsv2"

	vmStandardPrefix = "Standard_"
	vmPromoSuffix    = "_promo"

	vmSizeD2adsV5  = "Standard_D2ads_v5"
	vmSizeD4adsV5  = "Standard_D4ads_v5"
	vmSizeD8adsV5  = "Standard_D8ads_v5"
	vmSizeD16adsV5 = "Standard_D16ads_v5"
	vmSizeE2adsV5  = "Standard_E2ads_v5"
	vmSizeE4adsV5  = "Standard_E4ads_v5"
	vmSizeE8adsV5  = "Standard_E8ads_v5"
	vmSizeE16adsV5 = "Standard_E16ads_v5"
	vmSizeE20adsV5 = "Standard_E20ads_v5"
	vmSizeE32adsV5 = "Standard_E32ads_v5"
	vmSizeE48adsV5 = "Standard_E48ads_v5"
	vmSizeE64adsV5 = "Standard_E64ads_v5"

	vmReplacementsDv2 = "Dsv5, Ddsv5, Dasv5, Dadsv5, or v6 and v7 D or E series"
	vmReplacementsDv3 = "Dv5, Dsv5, Ddv5, Ddsv5, Dasv5, or Dadsv5"
	vmReplacementsEv3 = "Ev5, Esv5, Edv5, Edsv5, Easv5, or Eadsv5"
	vmReplacementsAv2 = "Bsv2, Basv2, Dsv5, Ddv5, or Dasv5"
	vmReplacementsB   = "Bsv2, Basv2, Dlsv5, or Dalsv5"
	vmReplacementsF   = "Dlsv5, Dldsv5, Dlsv6, or Falsv6"
	vmReplacementsL   = "Lsv3, Lasv3, Lsv4, or Lasv4"
	vmReplacementsHB  = "HBv3, HBv4, or HBv5"
	vmReplacementsNP  = "NDv2, NCads_H100_v5, or NCasT4_v3"
)

// vmSizeSpec describes the hardware capabilities of an Azure VM size used when
// comparing generation-upgrade pairs.
type vmSizeSpec struct {
	vCPUs        int
	memoryGiB    int
	tempDiskGiB  int
	maxDataDisks int
	maxNICs      int
}

// vmSizeSpecs maps canonical Standard_* VM size names to their published specs.
// Every source and target in vmGenerationUpgrades must appear here.
//
//nolint:gochecknoglobals,mnd // Static VM hardware spec table; numbers are Azure-published counts and GiB values.
var vmSizeSpecs = map[string]vmSizeSpec{
	"Standard_D2_v2":     {vCPUs: 2, memoryGiB: 7, tempDiskGiB: 100, maxDataDisks: 8, maxNICs: 2},
	"Standard_D3_v2":     {vCPUs: 4, memoryGiB: 14, tempDiskGiB: 200, maxDataDisks: 16, maxNICs: 4},
	"Standard_D4_v2":     {vCPUs: 8, memoryGiB: 28, tempDiskGiB: 400, maxDataDisks: 32, maxNICs: 8},
	"Standard_D5_v2":     {vCPUs: 16, memoryGiB: 56, tempDiskGiB: 800, maxDataDisks: 64, maxNICs: 8},
	"Standard_DS2_v2":    {vCPUs: 2, memoryGiB: 7, tempDiskGiB: 14, maxDataDisks: 8, maxNICs: 2},
	"Standard_DS3_v2":    {vCPUs: 4, memoryGiB: 14, tempDiskGiB: 28, maxDataDisks: 16, maxNICs: 4},
	"Standard_DS4_v2":    {vCPUs: 8, memoryGiB: 28, tempDiskGiB: 56, maxDataDisks: 32, maxNICs: 8},
	"Standard_DS5_v2":    {vCPUs: 16, memoryGiB: 56, tempDiskGiB: 112, maxDataDisks: 64, maxNICs: 8},
	vmSizeD2adsV5:        {vCPUs: 2, memoryGiB: 8, tempDiskGiB: 75, maxDataDisks: 4, maxNICs: 2},
	vmSizeD4adsV5:        {vCPUs: 4, memoryGiB: 16, tempDiskGiB: 150, maxDataDisks: 8, maxNICs: 2},
	vmSizeD8adsV5:        {vCPUs: 8, memoryGiB: 32, tempDiskGiB: 300, maxDataDisks: 16, maxNICs: 4},
	vmSizeD16adsV5:       {vCPUs: 16, memoryGiB: 64, tempDiskGiB: 600, maxDataDisks: 32, maxNICs: 8},
	"Standard_D32ads_v5": {vCPUs: 32, memoryGiB: 128, tempDiskGiB: 1200, maxDataDisks: 32, maxNICs: 8},
	"Standard_D48ads_v5": {vCPUs: 48, memoryGiB: 192, tempDiskGiB: 1800, maxDataDisks: 32, maxNICs: 8},
	"Standard_D64ads_v5": {vCPUs: 64, memoryGiB: 256, tempDiskGiB: 2400, maxDataDisks: 32, maxNICs: 8},
	"Standard_D2as_v5":   {vCPUs: 2, memoryGiB: 8, tempDiskGiB: 0, maxDataDisks: 4, maxNICs: 2},
	"Standard_D4as_v5":   {vCPUs: 4, memoryGiB: 16, tempDiskGiB: 0, maxDataDisks: 8, maxNICs: 2},
	"Standard_D8as_v5":   {vCPUs: 8, memoryGiB: 32, tempDiskGiB: 0, maxDataDisks: 16, maxNICs: 4},
	"Standard_D16as_v5":  {vCPUs: 16, memoryGiB: 64, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D32as_v5":  {vCPUs: 32, memoryGiB: 128, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D48as_v5":  {vCPUs: 48, memoryGiB: 192, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D64as_v5":  {vCPUs: 64, memoryGiB: 256, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D2s_v4":    {vCPUs: 2, memoryGiB: 8, tempDiskGiB: 0, maxDataDisks: 4, maxNICs: 2},
	"Standard_D4s_v4":    {vCPUs: 4, memoryGiB: 16, tempDiskGiB: 0, maxDataDisks: 8, maxNICs: 2},
	"Standard_D8s_v4":    {vCPUs: 8, memoryGiB: 32, tempDiskGiB: 0, maxDataDisks: 16, maxNICs: 4},
	"Standard_D16s_v4":   {vCPUs: 16, memoryGiB: 64, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D32s_v4":   {vCPUs: 32, memoryGiB: 128, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D48s_v4":   {vCPUs: 48, memoryGiB: 192, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D64s_v4":   {vCPUs: 64, memoryGiB: 256, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_D2ds_v4":   {vCPUs: 2, memoryGiB: 8, tempDiskGiB: 75, maxDataDisks: 4, maxNICs: 2},
	"Standard_D4ds_v4":   {vCPUs: 4, memoryGiB: 16, tempDiskGiB: 150, maxDataDisks: 8, maxNICs: 2},
	"Standard_D8ds_v4":   {vCPUs: 8, memoryGiB: 32, tempDiskGiB: 300, maxDataDisks: 16, maxNICs: 4},
	"Standard_D16ds_v4":  {vCPUs: 16, memoryGiB: 64, tempDiskGiB: 600, maxDataDisks: 32, maxNICs: 8},
	"Standard_D32ds_v4":  {vCPUs: 32, memoryGiB: 128, tempDiskGiB: 1200, maxDataDisks: 32, maxNICs: 8},
	"Standard_D48ds_v4":  {vCPUs: 48, memoryGiB: 192, tempDiskGiB: 1800, maxDataDisks: 32, maxNICs: 8},
	"Standard_D64ds_v4":  {vCPUs: 64, memoryGiB: 256, tempDiskGiB: 2400, maxDataDisks: 32, maxNICs: 8},
	vmSizeE2adsV5:        {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 75, maxDataDisks: 4, maxNICs: 2},
	vmSizeE4adsV5:        {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 150, maxDataDisks: 8, maxNICs: 2},
	vmSizeE8adsV5:        {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 300, maxDataDisks: 16, maxNICs: 4},
	vmSizeE16adsV5:       {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 600, maxDataDisks: 32, maxNICs: 8},
	vmSizeE20adsV5:       {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 750, maxDataDisks: 32, maxNICs: 8},
	vmSizeE32adsV5:       {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 1200, maxDataDisks: 32, maxNICs: 8},
	vmSizeE48adsV5:       {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 1800, maxDataDisks: 32, maxNICs: 8},
	vmSizeE64adsV5:       {vCPUs: 64, memoryGiB: 512, tempDiskGiB: 2400, maxDataDisks: 32, maxNICs: 8},
	"Standard_E2as_v5":   {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 0, maxDataDisks: 4, maxNICs: 2},
	"Standard_E4as_v5":   {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 0, maxDataDisks: 8, maxNICs: 2},
	"Standard_E8as_v5":   {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 0, maxDataDisks: 16, maxNICs: 4},
	"Standard_E16as_v5":  {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E20as_v5":  {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E32as_v5":  {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E48as_v5":  {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E64as_v5":  {vCPUs: 64, memoryGiB: 512, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E2s_v4":    {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 0, maxDataDisks: 4, maxNICs: 2},
	"Standard_E4s_v4":    {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 0, maxDataDisks: 8, maxNICs: 2},
	"Standard_E8s_v4":    {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 0, maxDataDisks: 16, maxNICs: 4},
	"Standard_E16s_v4":   {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E20s_v4":   {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E32s_v4":   {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E48s_v4":   {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E64s_v4":   {vCPUs: 64, memoryGiB: 504, tempDiskGiB: 0, maxDataDisks: 32, maxNICs: 8},
	"Standard_E2ds_v4":   {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 75, maxDataDisks: 4, maxNICs: 2},
	"Standard_E4ds_v4":   {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 150, maxDataDisks: 8, maxNICs: 2},
	"Standard_E8ds_v4":   {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 300, maxDataDisks: 16, maxNICs: 4},
	"Standard_E16ds_v4":  {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 600, maxDataDisks: 32, maxNICs: 8},
	"Standard_E20ds_v4":  {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 750, maxDataDisks: 32, maxNICs: 8},
	"Standard_E32ds_v4":  {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 1200, maxDataDisks: 32, maxNICs: 8},
	"Standard_E48ds_v4":  {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 1800, maxDataDisks: 32, maxNICs: 8},
	"Standard_E64ds_v4":  {vCPUs: 64, memoryGiB: 504, tempDiskGiB: 2400, maxDataDisks: 32, maxNICs: 8},
	"Standard_D11_v2":    {vCPUs: 2, memoryGiB: 14, tempDiskGiB: 100, maxDataDisks: 8, maxNICs: 2},
	"Standard_D12_v2":    {vCPUs: 4, memoryGiB: 28, tempDiskGiB: 200, maxDataDisks: 16, maxNICs: 4},
	"Standard_D13_v2":    {vCPUs: 8, memoryGiB: 56, tempDiskGiB: 400, maxDataDisks: 32, maxNICs: 8},
	"Standard_D14_v2":    {vCPUs: 16, memoryGiB: 112, tempDiskGiB: 800, maxDataDisks: 64, maxNICs: 8},
	"Standard_D15_v2":    {vCPUs: 20, memoryGiB: 140, tempDiskGiB: 1000, maxDataDisks: 64, maxNICs: 8},
	"Standard_DS11_v2":   {vCPUs: 2, memoryGiB: 14, tempDiskGiB: 28, maxDataDisks: 8, maxNICs: 2},
	"Standard_DS12_v2":   {vCPUs: 4, memoryGiB: 28, tempDiskGiB: 56, maxDataDisks: 16, maxNICs: 4},
	"Standard_DS13_v2":   {vCPUs: 8, memoryGiB: 56, tempDiskGiB: 112, maxDataDisks: 32, maxNICs: 8},
	"Standard_DS14_v2":   {vCPUs: 16, memoryGiB: 112, tempDiskGiB: 224, maxDataDisks: 64, maxNICs: 8},
	"Standard_DS15_v2":   {vCPUs: 20, memoryGiB: 140, tempDiskGiB: 280, maxDataDisks: 64, maxNICs: 8},
	"Standard_E2_v3":     {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 50, maxDataDisks: 4, maxNICs: 2},
	"Standard_E4_v3":     {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 100, maxDataDisks: 8, maxNICs: 2},
	"Standard_E8_v3":     {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 200, maxDataDisks: 16, maxNICs: 4},
	"Standard_E16_v3":    {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 400, maxDataDisks: 32, maxNICs: 8},
	"Standard_E20_v3":    {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 500, maxDataDisks: 32, maxNICs: 8},
	"Standard_E32_v3":    {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 800, maxDataDisks: 32, maxNICs: 8},
	"Standard_E48_v3":    {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 1200, maxDataDisks: 32, maxNICs: 8},
	"Standard_E64_v3":    {vCPUs: 64, memoryGiB: 432, tempDiskGiB: 1600, maxDataDisks: 32, maxNICs: 8},
	"Standard_E2s_v3":    {vCPUs: 2, memoryGiB: 16, tempDiskGiB: 32, maxDataDisks: 4, maxNICs: 2},
	"Standard_E4s_v3":    {vCPUs: 4, memoryGiB: 32, tempDiskGiB: 64, maxDataDisks: 8, maxNICs: 2},
	"Standard_E8s_v3":    {vCPUs: 8, memoryGiB: 64, tempDiskGiB: 128, maxDataDisks: 16, maxNICs: 4},
	"Standard_E16s_v3":   {vCPUs: 16, memoryGiB: 128, tempDiskGiB: 256, maxDataDisks: 32, maxNICs: 8},
	"Standard_E20s_v3":   {vCPUs: 20, memoryGiB: 160, tempDiskGiB: 320, maxDataDisks: 32, maxNICs: 8},
	"Standard_E32s_v3":   {vCPUs: 32, memoryGiB: 256, tempDiskGiB: 512, maxDataDisks: 32, maxNICs: 8},
	"Standard_E48s_v3":   {vCPUs: 48, memoryGiB: 384, tempDiskGiB: 768, maxDataDisks: 32, maxNICs: 8},
	"Standard_E64s_v3":   {vCPUs: 64, memoryGiB: 432, tempDiskGiB: 864, maxDataDisks: 32, maxNICs: 8},
}

// vmGenerationPair maps one older Azure VM size to its newer-generation target.
type vmGenerationPair struct {
	source    string
	target    string
	retiring  bool
	dv2Source bool
}

// vmGenerationUpgrades maps lowercased size names (without the Standard_ prefix)
// to their exact newer-generation target pair. Trailing _Promo names are excluded.
//
//nolint:gochecknoglobals // Static generation-upgrade table; immutable after init.
var vmGenerationUpgrades = map[string]vmGenerationPair{
	// Dv2 / DSv2 (2-5) -> Dadsv5.
	"d2_v2":  {source: "Standard_D2_v2", target: vmSizeD2adsV5, retiring: true, dv2Source: true},
	"d3_v2":  {source: "Standard_D3_v2", target: vmSizeD4adsV5, retiring: true, dv2Source: true},
	"d4_v2":  {source: "Standard_D4_v2", target: vmSizeD8adsV5, retiring: true, dv2Source: true},
	"d5_v2":  {source: "Standard_D5_v2", target: vmSizeD16adsV5, retiring: true, dv2Source: true},
	"ds2_v2": {source: "Standard_DS2_v2", target: vmSizeD2adsV5, retiring: true, dv2Source: true},
	"ds3_v2": {source: "Standard_DS3_v2", target: vmSizeD4adsV5, retiring: true, dv2Source: true},
	"ds4_v2": {source: "Standard_DS4_v2", target: vmSizeD8adsV5, retiring: true, dv2Source: true},
	"ds5_v2": {source: "Standard_DS5_v2", target: vmSizeD16adsV5, retiring: true, dv2Source: true},

	// Dv2 / DSv2 (11-15) -> Eadsv5.
	"d11_v2":  {source: "Standard_D11_v2", target: vmSizeE2adsV5, retiring: true, dv2Source: true},
	"d12_v2":  {source: "Standard_D12_v2", target: vmSizeE4adsV5, retiring: true, dv2Source: true},
	"d13_v2":  {source: "Standard_D13_v2", target: vmSizeE8adsV5, retiring: true, dv2Source: true},
	"d14_v2":  {source: "Standard_D14_v2", target: vmSizeE16adsV5, retiring: true, dv2Source: true},
	"d15_v2":  {source: "Standard_D15_v2", target: vmSizeE20adsV5, retiring: true, dv2Source: true},
	"ds11_v2": {source: "Standard_DS11_v2", target: vmSizeE2adsV5, retiring: true, dv2Source: true},
	"ds12_v2": {source: "Standard_DS12_v2", target: vmSizeE4adsV5, retiring: true, dv2Source: true},
	"ds13_v2": {source: "Standard_DS13_v2", target: vmSizeE8adsV5, retiring: true, dv2Source: true},
	"ds14_v2": {source: "Standard_DS14_v2", target: vmSizeE16adsV5, retiring: true, dv2Source: true},
	"ds15_v2": {source: "Standard_DS15_v2", target: vmSizeE20adsV5, retiring: true, dv2Source: true},

	// Dsv4 -> Dasv5.
	"d2s_v4":  {source: "Standard_D2s_v4", target: "Standard_D2as_v5"},
	"d4s_v4":  {source: "Standard_D4s_v4", target: "Standard_D4as_v5"},
	"d8s_v4":  {source: "Standard_D8s_v4", target: "Standard_D8as_v5"},
	"d16s_v4": {source: "Standard_D16s_v4", target: "Standard_D16as_v5"},
	"d32s_v4": {source: "Standard_D32s_v4", target: "Standard_D32as_v5"},
	"d48s_v4": {source: "Standard_D48s_v4", target: "Standard_D48as_v5"},
	"d64s_v4": {source: "Standard_D64s_v4", target: "Standard_D64as_v5"},

	// Ddsv4 -> Dadsv5.
	"d2ds_v4":  {source: "Standard_D2ds_v4", target: vmSizeD2adsV5},
	"d4ds_v4":  {source: "Standard_D4ds_v4", target: vmSizeD4adsV5},
	"d8ds_v4":  {source: "Standard_D8ds_v4", target: vmSizeD8adsV5},
	"d16ds_v4": {source: "Standard_D16ds_v4", target: vmSizeD16adsV5},
	"d32ds_v4": {source: "Standard_D32ds_v4", target: "Standard_D32ads_v5"},
	"d48ds_v4": {source: "Standard_D48ds_v4", target: "Standard_D48ads_v5"},
	"d64ds_v4": {source: "Standard_D64ds_v4", target: "Standard_D64ads_v5"},

	// Esv4 -> Easv5.
	"e2s_v4":  {source: "Standard_E2s_v4", target: "Standard_E2as_v5"},
	"e4s_v4":  {source: "Standard_E4s_v4", target: "Standard_E4as_v5"},
	"e8s_v4":  {source: "Standard_E8s_v4", target: "Standard_E8as_v5"},
	"e16s_v4": {source: "Standard_E16s_v4", target: "Standard_E16as_v5"},
	"e20s_v4": {source: "Standard_E20s_v4", target: "Standard_E20as_v5"},
	"e32s_v4": {source: "Standard_E32s_v4", target: "Standard_E32as_v5"},
	"e48s_v4": {source: "Standard_E48s_v4", target: "Standard_E48as_v5"},
	"e64s_v4": {source: "Standard_E64s_v4", target: "Standard_E64as_v5"},

	// Edsv4 -> Eadsv5.
	"e2ds_v4":  {source: "Standard_E2ds_v4", target: vmSizeE2adsV5},
	"e4ds_v4":  {source: "Standard_E4ds_v4", target: vmSizeE4adsV5},
	"e8ds_v4":  {source: "Standard_E8ds_v4", target: vmSizeE8adsV5},
	"e16ds_v4": {source: "Standard_E16ds_v4", target: vmSizeE16adsV5},
	"e20ds_v4": {source: "Standard_E20ds_v4", target: vmSizeE20adsV5},
	"e32ds_v4": {source: "Standard_E32ds_v4", target: vmSizeE32adsV5},
	"e48ds_v4": {source: "Standard_E48ds_v4", target: vmSizeE48adsV5},
	"e64ds_v4": {source: "Standard_E64ds_v4", target: vmSizeE64adsV5},

	// Ev3 / Esv3 -> Eadsv5.
	"e2_v3":   {source: "Standard_E2_v3", target: vmSizeE2adsV5, retiring: true},
	"e4_v3":   {source: "Standard_E4_v3", target: vmSizeE4adsV5, retiring: true},
	"e8_v3":   {source: "Standard_E8_v3", target: vmSizeE8adsV5, retiring: true},
	"e16_v3":  {source: "Standard_E16_v3", target: vmSizeE16adsV5, retiring: true},
	"e20_v3":  {source: "Standard_E20_v3", target: vmSizeE20adsV5, retiring: true},
	"e32_v3":  {source: "Standard_E32_v3", target: vmSizeE32adsV5, retiring: true},
	"e48_v3":  {source: "Standard_E48_v3", target: vmSizeE48adsV5, retiring: true},
	"e64_v3":  {source: "Standard_E64_v3", target: vmSizeE64adsV5, retiring: true},
	"e2s_v3":  {source: "Standard_E2s_v3", target: vmSizeE2adsV5, retiring: true},
	"e4s_v3":  {source: "Standard_E4s_v3", target: vmSizeE4adsV5, retiring: true},
	"e8s_v3":  {source: "Standard_E8s_v3", target: vmSizeE8adsV5, retiring: true},
	"e16s_v3": {source: "Standard_E16s_v3", target: vmSizeE16adsV5, retiring: true},
	"e20s_v3": {source: "Standard_E20s_v3", target: vmSizeE20adsV5, retiring: true},
	"e32s_v3": {source: "Standard_E32s_v3", target: vmSizeE32adsV5, retiring: true},
	"e48s_v3": {source: "Standard_E48s_v3", target: vmSizeE48adsV5, retiring: true},
	"e64s_v3": {source: "Standard_E64s_v3", target: vmSizeE64adsV5, retiring: true},
}

// vmSeriesRetirement records a scheduled or past Azure VM series retirement.
type vmSeriesRetirement struct {
	series       string
	date         time.Time
	restricted   bool
	replacements string
	// commercialOnly marks a retirement that Microsoft says does not apply to
	// Azure Government, Azure operated by 21Vianet, or sovereign clouds.
	commercialOnly bool
}

// nonCommercialRegionPrefixes start the region names of Azure Government,
// Azure operated by 21Vianet, and the sovereign clouds.
//
//nolint:gochecknoglobals // Static lookup table; immutable after init.
var nonCommercialRegionPrefixes = []string{"usgov", "usdod", "usnat", "ussec", "china", "bleu", "delos"}

// isCommercialRegion accepts "usgovvirginia" and "US Gov Virginia" alike. An
// empty region counts as commercial, the common case.
func isCommercialRegion(region string) bool {
	name := strings.ToLower(strings.ReplaceAll(region, " ", ""))
	return !slices.ContainsFunc(nonCommercialRegionPrefixes, func(prefix string) bool {
		return strings.HasPrefix(name, prefix)
	})
}

// vmRetirementCalendar maps an Azure VM series name to its retirement date
// (00:00 UTC, inclusive) and guidance metadata.
//
// Source: Microsoft, "Azure VM sizes retirement and capacity restrictions",
// https://learn.microsoft.com/azure/virtual-machines/sizes/lifecycle/retirements-and-capacity-restrictions
// (read 2026-12-25).
// Replacement series guidance: Microsoft, "Retired sizes modernization guide",
// https://learn.microsoft.com/azure/virtual-machines/sizes/lifecycle/retirement/retired-sizes-modernization-guide.
//
// How to update: when Microsoft publishes or revises a VM series retirement
// date or capacity restriction, update the row in vmRetirementCalendar (and
// exactRetiredVMSizes / vmSeriesPatternTable if a new series pattern is added),
// update vmRetirementsReadDate to the date the page was read, and update the
// table assertions in internal/pricing/recommendations_test.go.
//
//nolint:gochecknoglobals // Static retirement calendar; immutable after init.
var vmRetirementCalendar = map[string]vmSeriesRetirement{
	// 2028-05-01.
	"D": {
		date:         time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsDv2,
	},
	"Ds": {
		date:         time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsDv2,
	},
	"Dv2": {
		date:         time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsDv2,
	},
	"Dsv2": {
		date:         time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsDv2,
	},
	"Ls": {
		date:         time.Date(2028, time.May, 1, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsL,
	},

	// 2028-11-15.
	vmSeriesAv2: {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsAv2,
	},
	"B": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsB,
	},
	"F": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsF,
	},
	"Fs": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsF,
	},
	"Fsv2": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsF,
	},
	"G": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsL,
	},
	"Gs": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsL,
	},
	"Lsv2": {
		date:         time.Date(2028, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:   true,
		replacements: vmReplacementsL,
	},

	// 2029-11-15.
	vmSeriesDv3: {
		date:           time.Date(2029, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:     true,
		replacements:   vmReplacementsDv3,
		commercialOnly: true,
	},
	vmSeriesDsv3: {
		date:           time.Date(2029, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:     true,
		replacements:   vmReplacementsDv3,
		commercialOnly: true,
	},
	vmSeriesEv3: {
		date:           time.Date(2029, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:     true,
		replacements:   vmReplacementsEv3,
		commercialOnly: true,
	},
	vmSeriesEsv3: {
		date:           time.Date(2029, time.November, 15, 0, 0, 0, 0, time.UTC),
		restricted:     true,
		replacements:   vmReplacementsEv3,
		commercialOnly: true,
	},

	// 2029-10-31.
	"DCsv3":  {date: time.Date(2029, time.October, 31, 0, 0, 0, 0, time.UTC)},
	"DCdsv3": {date: time.Date(2029, time.October, 31, 0, 0, 0, 0, time.UTC)},

	// 2027-05-31.
	"NP":   {date: time.Date(2027, time.May, 31, 0, 0, 0, 0, time.UTC), replacements: vmReplacementsNP},
	"HC":   {date: time.Date(2027, time.May, 31, 0, 0, 0, 0, time.UTC)},
	"HBv2": {date: time.Date(2027, time.May, 31, 0, 0, 0, 0, time.UTC), replacements: vmReplacementsHB},

	// 2027-03-31 (exact M192 v2 sizes).
	vmSeriesM192v2: {date: time.Date(2027, time.March, 31, 0, 0, 0, 0, time.UTC)},

	// Already retired.
	"NVv3":        {date: time.Date(2026, time.September, 30, 0, 0, 0, 0, time.UTC)},
	"NVv4":        {date: time.Date(2026, time.September, 30, 0, 0, 0, 0, time.UTC)},
	vmSeriesNCv3:  {date: time.Date(2025, time.September, 30, 0, 0, 0, 0, time.UTC)},
	vmSeriesDCsv2: {date: time.Date(2026, time.June, 30, 0, 0, 0, 0, time.UTC)},
	"DCas_cc_v5":  {date: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)},
	"DCads_cc_v5": {date: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)},
	"ECas_cc_v5":  {date: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)},
	"ECads_cc_v5": {date: time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)},
}

type vmSeriesKey struct {
	family    string
	features  string
	qualifier string
	version   string
}

// vmSeriesPatternTable maps parsed VM size components to their retiring series
// key in vmRetirementCalendar.
//
//nolint:gochecknoglobals // Static VM series classification table; immutable after init.
var vmSeriesPatternTable = map[vmSeriesKey]string{
	{family: "d"}:                                                   "D",
	{family: "d", version: "v2"}:                                    "Dv2",
	{family: "d", version: "v3"}:                                    vmSeriesDv3,
	{family: "d", features: "i", version: "v3"}:                     vmSeriesDv3,
	{family: "d", features: "s", version: "v3"}:                     vmSeriesDsv3,
	{family: "d", features: "is", version: "v3"}:                    vmSeriesDsv3,
	{family: "ds"}:                                                  "Ds",
	{family: "ds", version: "v2"}:                                   "Dsv2",
	{family: "e", version: "v3"}:                                    vmSeriesEv3,
	{family: "e", features: "i", version: "v3"}:                     vmSeriesEv3,
	{family: "e", features: "s", version: "v3"}:                     vmSeriesEsv3,
	{family: "e", features: "is", version: "v3"}:                    vmSeriesEsv3,
	{family: "a", version: "v2"}:                                    vmSeriesAv2,
	{family: "a", features: "m", version: "v2"}:                     vmSeriesAv2,
	{family: "b", features: "s"}:                                    "B",
	{family: "b", features: "ls"}:                                   "B",
	{family: "b", features: "ms"}:                                   "B",
	{family: "f"}:                                                   "F",
	{family: "f", features: "s"}:                                    "Fs",
	{family: "f", features: "s", version: "v2"}:                     "Fsv2",
	{family: "g"}:                                                   "G",
	{family: "gs"}:                                                  "Gs",
	{family: "l", features: "s"}:                                    "Ls",
	{family: "l", features: "s", version: "v2"}:                     "Lsv2",
	{family: "nv", features: "s", version: "v3"}:                    "NVv3",
	{family: "nv", features: "as", version: "v4"}:                   "NVv4",
	{family: "nc", features: "s", version: "v3"}:                    vmSeriesNCv3,
	{family: "nc", features: "rs", version: "v3"}:                   vmSeriesNCv3,
	{family: "np", features: "s"}:                                   "NP",
	{family: "hc", features: "rs"}:                                  "HC",
	{family: "hb", features: "rs", version: "v2"}:                   "HBv2",
	{family: "dc", version: "v2"}:                                   vmSeriesDCsv2,
	{family: "dc", features: "s", version: "v2"}:                    vmSeriesDCsv2,
	{family: "dc", features: "s", version: "v3"}:                    "DCsv3",
	{family: "dc", features: "ds", version: "v3"}:                   "DCdsv3",
	{family: "dc", features: "as", qualifier: "cc", version: "v5"}:  "DCas_cc_v5",
	{family: "dc", features: "ads", qualifier: "cc", version: "v5"}: "DCads_cc_v5",
	{family: "ec", features: "as", qualifier: "cc", version: "v5"}:  "ECas_cc_v5",
	{family: "ec", features: "ads", qualifier: "cc", version: "v5"}: "ECads_cc_v5",
}

// exactRetiredVMSizes lists the sizes, lowercase and without Standard_, that
// retire on their own rather than with a series (M192 v2).
//
//nolint:gochecknoglobals // Static lookup table; immutable after init.
var exactRetiredVMSizes = []string{
	"m192idms_v2",
	"m192ids_v2",
	"m192ims_v2",
	"m192is_v2",
}

func stripStandardPrefix(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == pulumiUnknownValue {
		return "", false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "basic_") {
		return "", false
	}
	return strings.TrimPrefix(lower, strings.ToLower(vmStandardPrefix)), true
}

func lookupVMGenerationUpgrade(rawSize string) (vmGenerationPair, bool) {
	body, ok := stripStandardPrefix(rawSize)
	if !ok {
		return vmGenerationPair{}, false
	}
	pair, found := vmGenerationUpgrades[body]
	return pair, found
}

// canonicalVMSize writes a size the way Azure does, whatever casing it came in:
// the family in capitals and the rest in lower case, such as Standard_NC24rs_v3.
// Recommendation ids depend on it.
func canonicalVMSize(rawSize string) string {
	body, ok := stripStandardPrefix(rawSize)
	if !ok {
		return ""
	}
	digits := strings.IndexAny(body, "0123456789")
	if digits < 0 {
		return vmStandardPrefix + body
	}
	name := vmStandardPrefix + strings.ToUpper(body[:digits]) + body[digits:]
	if base, promo := strings.CutSuffix(name, vmPromoSuffix); promo {
		return base + "_Promo"
	}
	return name
}

func lookupVMRetirement(rawSize string) (vmSeriesRetirement, bool) {
	series, ok := parseVMSeries(rawSize)
	if !ok {
		return vmSeriesRetirement{}, false
	}
	entry, found := vmRetirementCalendar[series]
	if !found {
		return vmSeriesRetirement{}, false
	}
	entry.series = series
	return entry, true
}

// parseVMSeries classifies an Azure VM size name into its retiring series key
// in vmRetirementCalendar. Non-retiring sizes, unknown placeholders, Basic_A*,
// and malformed strings return ("", false).
func parseVMSeries(rawSize string) (string, bool) {
	body, ok := stripStandardPrefix(rawSize)
	if !ok {
		return "", false
	}
	if slices.Contains(exactRetiredVMSizes, body) {
		return vmSeriesM192v2, true
	}
	body = strings.TrimSuffix(body, vmPromoSuffix)

	key, ok := splitVMSizeKey(body)
	if !ok {
		return "", false
	}
	series, found := vmSeriesPatternTable[key]
	return series, found
}

func splitVMSizeKey(body string) (vmSeriesKey, bool) {
	parts := strings.Split(body, "_")
	if slices.Contains(parts, "") {
		return vmSeriesKey{}, false
	}
	family, features, ok := parseVMSizeHead(parts[0])
	if !ok {
		return vmSeriesKey{}, false
	}

	const (
		vmPartsHeadOnly = 1
		vmPartsWithTwo  = 2
		vmPartsWithQual = 3
	)
	switch len(parts) {
	case vmPartsHeadOnly:
		return vmSeriesKey{family: family, features: features}, true
	case vmPartsWithTwo:
		if isVMVersionToken(parts[1]) {
			return vmSeriesKey{family: family, features: features, version: parts[1]}, true
		}
		return vmSeriesKey{family: family, features: features, qualifier: parts[1]}, true
	case vmPartsWithQual:
		if !isVMVersionToken(parts[2]) {
			return vmSeriesKey{}, false
		}
		return vmSeriesKey{family: family, features: features, qualifier: parts[1], version: parts[2]}, true
	default:
		return vmSeriesKey{}, false
	}
}

// parseVMSizeHead parses "<family><digits>(-<digits>)?<features>" from a
// lowercased Azure VM size head token.
func parseVMSizeHead(head string) (string, string, bool) {
	i := 0
	for i < len(head) && head[i] >= 'a' && head[i] <= 'z' {
		i++
	}
	if i == 0 {
		return "", "", false
	}
	family := head[:i]

	numStart := i
	for i < len(head) && head[i] >= '0' && head[i] <= '9' {
		i++
	}
	if i == numStart {
		return "", "", false
	}

	if i < len(head) && head[i] == '-' {
		i++
		subStart := i
		for i < len(head) && head[i] >= '0' && head[i] <= '9' {
			i++
		}
		if i == subStart {
			return "", "", false
		}
	}

	featStart := i
	for i < len(head) && head[i] >= 'a' && head[i] <= 'z' {
		i++
	}
	if i != len(head) {
		return "", "", false
	}
	return family, head[featStart:], true
}

func isVMVersionToken(tok string) bool {
	if len(tok) < 2 || tok[0] != 'v' {
		return false
	}
	for i := 1; i < len(tok); i++ {
		if tok[i] < '0' || tok[i] > '9' {
			return false
		}
	}
	return true
}
