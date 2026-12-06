package showcase

// Fictional Bangladeshi names, paired English and Bangla so neither spelling
// is produced by transliterating the other. They name no real person: the
// school, its staff and its pupils are invented for demonstration.

type namePair struct{ en, bn string }

var maleGiven = []namePair{
	{"Arif", "আরিফ"}, {"Tanvir", "তানভীর"}, {"Mahin", "মাহিন"}, {"Rafi", "রাফি"},
	{"Samiul", "সামিউল"}, {"Farhan", "ফারহান"}, {"Imran", "ইমরান"}, {"Nafis", "নাফিস"},
	{"Rakib", "রাকিব"}, {"Shakib", "সাকিব"}, {"Fardin", "ফারদিন"}, {"Ayman", "আয়মান"},
	{"Jubayer", "জুবায়ের"}, {"Sabbir", "সাব্বির"}, {"Mehedi", "মেহেদী"}, {"Towhid", "তৌহিদ"},
	{"Ashik", "আশিক"}, {"Nayeem", "নাঈম"}, {"Shamim", "শামীম"}, {"Rezaul", "রেজাউল"},
}

var femaleGiven = []namePair{
	{"Ayesha", "আয়েশা"}, {"Nusrat", "নুসরাত"}, {"Sadia", "সাদিয়া"}, {"Maliha", "মালিহা"},
	{"Sumaiya", "সুমাইয়া"}, {"Samira", "সামিরা"}, {"Fariha", "ফারিহা"}, {"Nafisa", "নাফিসা"},
	{"Tamanna", "তামান্না"}, {"Tania", "তানিয়া"}, {"Lamia", "লামিয়া"}, {"Tasnim", "তাসনিম"},
	{"Jannatul", "জান্নাতুল"}, {"Mitu", "মিতু"}, {"Rubina", "রুবিনা"}, {"Shirin", "শিরিন"},
	{"Habiba", "হাবিবা"}, {"Marzia", "মারজিয়া"}, {"Sanjida", "সানজিদা"}, {"Ruma", "রুমা"},
}

var muslimSurnames = []namePair{
	{"Rahman", "রহমান"}, {"Islam", "ইসলাম"}, {"Ahmed", "আহমেদ"}, {"Hossain", "হোসেন"},
	{"Chowdhury", "চৌধুরী"}, {"Karim", "করিম"}, {"Alam", "আলম"}, {"Khan", "খান"},
	{"Kabir", "কবির"}, {"Mahmud", "মাহমুদ"}, {"Siddique", "সিদ্দিক"}, {"Mondol", "মণ্ডল"},
}

var hinduGiven = []namePair{
	{"Bipul", "বিপুল"}, {"Ranjit", "রঞ্জিত"}, {"Shuvo", "শুভ"}, {"Amit", "অমিত"},
	{"Priya", "প্রিয়া"}, {"Shikha", "শিখা"}, {"Mita", "মিতা"}, {"Dipa", "দীপা"},
	{"Joy", "জয়"}, {"Tapan", "তপন"}, {"Rupa", "রূপা"}, {"Shilpi", "শিল্পী"},
}

var hinduSurnames = []namePair{
	{"Das", "দাস"}, {"Saha", "সাহা"}, {"Roy", "রায়"}, {"Dey", "দে"},
	{"Chakraborty", "চক্রবর্তী"}, {"Bhattacharjee", "ভট্টাচার্য"}, {"Sarkar", "সরকার"},
}

var fatherGiven = []namePair{
	{"Abdul", "আব্দুল"}, {"Mohammad", "মোহাম্মদ"}, {"Nurul", "নুরুল"}, {"Siddiqur", "সিদ্দিকুর"},
	{"Aminul", "আমিনুল"}, {"Lutfur", "লুৎফুর"}, {"Jahirul", "জহিরুল"}, {"Moazzem", "মোয়াজ্জেম"},
}

var motherGiven = []namePair{
	{"Rahima", "রহিমা"}, {"Fatema", "ফাতেমা"}, {"Salma", "সালমা"}, {"Nurjahan", "নুরজাহান"},
	{"Hasina", "হাসিনা"}, {"Mariam", "মরিয়ম"}, {"Shahida", "শাহিদা"}, {"Rokeya", "রোকেয়া"},
}

var hinduParentGiven = []namePair{
	{"Sujit", "সুজিত"}, {"Nikhil", "নিখিল"}, {"Gouranga", "গৌরাঙ্গ"}, {"Anima", "অনিমা"},
	{"Kalpana", "কল্পনা"}, {"Sandhya", "সন্ধ্যা"},
}

// pupilName builds one pupil's name. Every ninth pupil is Hindu, so the
// religion choice and the combined religion lessons both have real rosters.
func pupilName(index int) (en, bn, gender, religion string) {
	gender = "male"
	if index%2 == 1 {
		gender = "female"
	}
	if religionOf(index) == "112" {
		religion = "112"
		given := hinduGiven[index%len(hinduGiven)]
		// The Hindu given-name list alternates men and women after four
		// entries; the gender follows the name rather than the index.
		if index%len(hinduGiven) >= 4 && index%len(hinduGiven) <= 7 {
			gender = "female"
		} else {
			gender = "male"
		}
		last := hinduSurnames[(index/len(hinduGiven))%len(hinduSurnames)]
		return given.en + " " + last.en, given.bn + " " + last.bn, gender, religion
	}
	religion = "111"
	given := maleGiven[(index/2)%len(maleGiven)]
	if gender == "female" {
		given = femaleGiven[(index/2)%len(femaleGiven)]
	}
	last := muslimSurnames[(index/(2*len(maleGiven))+index%3)%len(muslimSurnames)]
	return given.en + " " + last.en, given.bn + " " + last.bn, gender, religion
}

// guardianName builds a guardian for a pupil: the father for an odd index,
// the mother otherwise, sharing the pupil's family name.
func guardianName(index int, pupilEN, pupilBN, religion string) (en, bn, relationship string) {
	surnameEN, surnameBN := familyName(pupilEN, pupilBN)
	if religion == "112" {
		g := hinduParentGiven[index%len(hinduParentGiven)]
		relationship = "Father"
		if index%len(hinduParentGiven) >= 3 {
			relationship = "Mother"
		}
		return g.en + " " + surnameEN, g.bn + " " + surnameBN, relationship
	}
	if index%2 == 0 {
		g := fatherGiven[index%len(fatherGiven)]
		return g.en + " " + surnameEN, g.bn + " " + surnameBN, "Father"
	}
	g := motherGiven[index%len(motherGiven)]
	return g.en + " " + surnameEN, g.bn + " " + surnameBN, "Mother"
}

func familyName(en, bn string) (string, string) {
	lastEN, lastBN := en, bn
	for i := len(en) - 1; i >= 0; i-- {
		if en[i] == ' ' {
			lastEN = en[i+1:]
			break
		}
	}
	for i := len(bn) - 1; i >= 0; i-- {
		if bn[i] == ' ' {
			lastBN = bn[i+1:]
			break
		}
	}
	return lastEN, lastBN
}

// religionOf is the faith of one pupil of the roster: about one in nine is
// Hindu, which is roughly the national proportion and enough to give every
// section a Hindu religion lesson.
func religionOf(index int) string {
	if index%9 == 4 {
		return "112"
	}
	return "111"
}
