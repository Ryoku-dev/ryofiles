// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"bytes"
	"unicode/utf8"
)

// A Mac writes é in a file name as an e and an accent, a keyboard here as one
// sign. joinLetters makes one of the two. Only small letters are here, since
// what is looked for is lowered first.
var letterMarks = map[rune][2]string{
	'\u0300': {"aeiouünеиēōwâăêôơưyἀἁἐἑἠἡἰἱὀὁὐὑὠὡαεηιουω᾿ϊ῾ϋ¨", "àèìòùǜǹѐѝḕṑẁầằềồờừỳἂἃἒἓἢἣἲἳὂὃὒὓὢὣὰὲὴὶὸὺὼ῍ῒ῝ῢ῭"},
	'\u0301': {"aeiouyclnrszügåæø¨ϊαεηιϋουωϒгкçēïkmõōpũwâăêôơưἀἁἐἑἠἡἰἱὀὁὐὑὠὡ᾿῾", "áéíóúýćĺńŕśźǘǵǻǽǿ΅ΐάέήίΰόύώϓѓќḉḗḯḱḿṍṓṕṹẃấắếốớứἄἅἔἕἤἥἴἵὄὅὔὕὤὥ῎῞"},
	'\u0302': {"aeioucghjswyzạẹọ", "âêîôûĉĝĥĵŝŵŷẑậệộ"},
	'\u0303': {"anoiuvâăeêôơưy", "ãñõĩũṽẫẵẽễỗỡữỹ"},
	'\u0304': {"aeiouüäȧæǫöõȯyиуgḷṛαιυ", "āēīōūǖǟǡǣǭȫȭȱȳӣӯḡḹṝᾱῑῡ"},
	'\u0306': {"aegiouиужаеȩạαιυ", "ăĕğĭŏŭйўӂӑӗḝặᾰῐῠ"},
	'\u0307': {"cegzaobdfhmnprsśšṣtwxyſ", "ċėġżȧȯḃḋḟḣṁṅṗṙṡṥṧṩṫẇẋẏẛ"},
	'\u0308': {"aeiouyιυϒеіаәжзиоөэучыhõūwxt", "äëïöüÿϊϋϔёїӓӛӝӟӥӧӫӭӱӵӹḧṏṻẅẍẗ"},
	'\u0309': {"aâăeêioôơuưy", "ảẩẳẻểỉỏổởủửỷ"},
	'\u030a': {"auwy", "åůẘẙ"},
	'\u030b': {"ouу", "őűӳ"},
	'\u030c': {"cdelnrstzaiouügkʒjh", "čďěľňřšťžǎǐǒǔǚǧǩǯǰȟ"},
	'\u030f': {"aeioruѵ", "ȁȅȉȍȑȕѷ"},
	'\u0311': {"aeioru", "ȃȇȋȏȓȗ"},
	'\u0313': {"αεηιουωρ", "ἀἐἠἰὀὐὠῤ"},
	'\u0314': {"αεηιουωρ", "ἁἑἡἱὁὑὡῥ"},
	'\u031b': {"ou", "ơư"},
	'\u0323': {"bdhklmnrstvwzaeioơuưy", "ḅḍḥḳḷṃṇṛṣṭṿẉẓạẹịọợụựỵ"},
	'\u0324': {"u", "ṳ"},
	'\u0325': {"a", "ḁ"},
	'\u0326': {"st", "șț"},
	'\u0327': {"cgklnrstedh", "çģķļņŗşţȩḑḩ"},
	'\u0328': {"aeiuo", "ąęįųǫ"},
	'\u032d': {"delntu", "ḓḙḽṋṱṷ"},
	'\u032e': {"h", "ḫ"},
	'\u0330': {"eiu", "ḛḭṵ"},
	'\u0331': {"bdklnrtzh", "ḇḏḵḻṉṟṯẕẖ"},
	'\u0342': {"ἀἁἠἡἰἱὐὑὠὡα¨η᾿ιϊ῾υϋω", "ἆἇἦἧἶἷὖὗὦὧᾶ῁ῆ῏ῖῗ῟ῦῧῶ"},
	'\u0345': {"ἀἁἂἃἄἅἆἇἠἡἢἣἤἥἦἧὠὡὢὣὤὥὦὧὰαάᾶὴηήῆὼωώῶ", "ᾀᾁᾂᾃᾄᾅᾆᾇᾐᾑᾒᾓᾔᾕᾖᾗᾠᾡᾢᾣᾤᾥᾦᾧᾲᾳᾴᾷῂῃῄῇῲῳῴῷ"},
	'\u0653': {"ا", "آ"},
	'\u0654': {"اويەہے", "أؤئۀۂۓ"},
	'\u0655': {"ا", "إ"},
	'\u093c': {"नरळ", "ऩऱऴ"},
	'\u0c56': {"ె", "ై"},
	'\u0dca': {"ෙො", "ේෝ"},
	'\u3099': {"かきくけこさしすせそたちつてとはひふへほうゝカキクケコサシスセソタチツテトハヒフヘホウワヰヱヲヽ", "がぎぐげござじずぜぞだぢづでどばびぶべぼゔゞガギグゲゴザジズゼゾダヂヅデドバビブベボヴヷヸヹヺヾ"},
	'\u309a': {"はひふへほハヒフヘホ", "ぱぴぷぺぽパピプペポ"},
}

var letterPairs = func() map[[2]rune]rune {
	pairs := map[[2]rune]rune{}
	for mark, both := range letterMarks {
		whole := []rune(both[1])
		for i, letter := range []rune(both[0]) {
			pairs[[2]rune{letter, mark}] = whole[i]
		}
	}
	return pairs
}()

func isLetterPart(r rune) bool {
	return r >= 0x300 && r < 0x370 || r >= 0x653 && r <= 0x655 || r >= 0x1161 && r <= 0x11c2 ||
		r == 0x93c || r == 0xc56 || r == 0xdca || r == 0x3099 || r == 0x309a
}

func joinLetters(text []byte) []byte {
	if bytes.IndexFunc(text, isLetterPart) < 0 {
		return text
	}
	out := make([]byte, 0, len(text))
	before, at := rune(-1), 0
	for _, r := range string(text) {
		if isLetterPart(r) {
			whole, fits := letterPairs[[2]rune{before, r}]
			switch {
			// Korean is counted: a syllable is its first sound, its vowel, its end
			case before >= 0x1100 && before <= 0x1112 && r >= 0x1161 && r <= 0x1175:
				whole, fits = 0xac00+((before-0x1100)*21+r-0x1161)*28, true
			case before >= 0xac00 && before <= 0xd7a3 && (before-0xac00)%28 == 0 && r >= 0x11a8:
				whole, fits = before+r-0x11a7, true
			}
			if fits {
				before, out = whole, utf8.AppendRune(out[:at], whole)
				continue
			}
		}
		before, at = r, len(out)
		out = utf8.AppendRune(out, r)
	}
	return out
}
