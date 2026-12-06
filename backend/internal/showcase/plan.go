package showcase

// The showcase school: an NCTB-style secondary school with classes 6 to 10,
// a science/business/humanities split in classes 9 and 10, and a teaching
// roster whose weekly load is spread so that no teacher takes more than five
// periods on any day.
//
// Everything here is plain data: what the school *should* have. What it
// already has is read first (see discover.go), and only the difference is
// created. Subject codes are the NCTB codes a Bangladeshi school already
// uses, so an existing subject is recognised instead of duplicated.

// The school day: seven 40-minute periods from 08:00, with the tiffin break
// after the fourth period. The class planner (and the planner screen) fix
// the break at exactly 45 minutes, so the day ends at 13:25.
const (
	dayStart      = "08:00"
	dayEnd        = "13:25"
	breakStart    = "10:40"
	breakMinutes  = 45
	periodMinutes = 40
	periodsPerDay = 7
	// Teaching days: Sunday to Thursday. Friday and Saturday are the
	// weekly off days.
	teachingDays = 5
	maxPerDay    = 5
)

// weekSlots is how many lesson slots one section's week holds.
const weekSlots = teachingDays * periodsPerDay

// teachingDayNumbers are Sunday (0) to Thursday (4).
var teachingDayNumbers = []int{0, 1, 2, 3, 4}

// weeklyOffDays are Friday (5) and Saturday (6).
var weeklyOffDays = []int{5, 6}

// subjectSpec is one subject of the national curriculum the school teaches.
// The code is the NCTB subject code, which is how an existing subject is
// matched; placeholder names are only used when the subject has to be made.
type subjectSpec struct {
	code, en, bn string
	// family groups the subjects one teacher is qualified to take.
	family string
	// practical marks a subject whose marks are split CQ, MCQ and practical.
	practical bool
	// single marks a subject carried on a single total mark (no CQ/MCQ).
	single bool
	// placeholderEN is a name the school may have stored as a stand-in; when
	// an existing subject carries it, the proper name replaces it.
	placeholderEN string
}

// subjectCatalogue is every subject of the showcase year, by NCTB code.
var subjectCatalogue = []subjectSpec{
	{code: "101", en: "Bangla 1st Paper", bn: "বাংলা ১ম পত্র", family: "bangla"},
	{code: "102", en: "Bangla 2nd Paper", bn: "বাংলা ২য় পত্র", family: "bangla"},
	{code: "107", en: "English 1st Paper", bn: "ইংরেজি ১ম পত্র", family: "english"},
	{code: "108", en: "English 2nd Paper", bn: "ইংরেজি ২য় পত্র", family: "english"},
	{code: "109", en: "Mathematics", bn: "গণিত", family: "maths"},
	{code: "110", en: "Geography and Environment", bn: "ভূগোল ও পরিবেশ", family: "social"},
	{code: "111", en: "Islam and Moral Education", bn: "ইসলাম ও নৈতিক শিক্ষা", family: "islam", placeholderEN: "RELIGION"},
	{code: "112", en: "Hindu Religion and Moral Education", bn: "হিন্দুধর্ম ও নৈতিক শিক্ষা", family: "hindu"},
	{code: "127", en: "General Science", bn: "বিজ্ঞান", family: "science", practical: true},
	{code: "134", en: "Agriculture Studies", bn: "কৃষিশিক্ষা", family: "agriculture", practical: true},
	{code: "136", en: "Physics", bn: "পদার্থবিজ্ঞান", family: "physical", practical: true},
	{code: "137", en: "Chemistry", bn: "রসায়ন", family: "physical", practical: true},
	{code: "138", en: "Biology", bn: "জীববিজ্ঞান", family: "biology", practical: true},
	{code: "139", en: "Higher Mathematics", bn: "উচ্চতর গণিত", family: "maths", practical: true},
	{code: "140", en: "Civics and Citizenship", bn: "পৌরনীতি ও নাগরিকতা", family: "social"},
	{code: "141", en: "Economics", bn: "অর্থনীতি", family: "commerce"},
	{code: "143", en: "Business Entrepreneurship", bn: "ব্যবসায় উদ্যোগ", family: "commerce"},
	{code: "146", en: "Accounting", bn: "হিসাববিজ্ঞান", family: "commerce"},
	{code: "147", en: "Physical Education and Health", bn: "শারীরিক শিক্ষা ও স্বাস্থ্য", family: "physed", single: true},
	{code: "148", en: "Arts and Crafts", bn: "চারু ও কারুকলা", family: "arts", single: true},
	{code: "150", en: "Bangladesh and Global Studies", bn: "বাংলাদেশ ও বিশ্বপরিচয়", family: "social"},
	{code: "151", en: "Home Science", bn: "গার্হস্থ্য বিজ্ঞান", family: "homescience", practical: true},
	{code: "152", en: "Finance and Banking", bn: "ফিন্যান্স ও ব্যাংকিং", family: "commerce"},
	{code: "153", en: "History and World Civilisation", bn: "বাংলাদেশের ইতিহাস ও বিশ্বসভ্যতা", family: "social"},
	{code: "154", en: "Information and Communication Technology", bn: "তথ্য ও যোগাযোগ প্রযুক্তি", family: "ict", single: true},
}

func subjectSpecOf(code string) (subjectSpec, bool) {
	for _, s := range subjectCatalogue {
		if s.code == code {
			return s, true
		}
	}
	return subjectSpec{}, false
}

// groupSpec is one of the streams classes 9 and 10 are split into. Each has
// one section of its own, which is how the school already runs them, so a
// group's subjects are ordinary lessons of that section.
type groupSpec struct {
	code, en, bn string
	// section is the section letter the stream occupies.
	section string
	// keywords recognise an existing section that already holds this stream.
	keywords []string
}

var groupSpecs = []groupSpec{
	{"SCI", "Science", "বিজ্ঞান", "A", []string{"SCIENCE", "SCI"}},
	{"BUS", "Business Studies", "ব্যবসায় শিক্ষা", "B", []string{"COMMERCE", "BUSINESS", "BUS", "COM"}},
	{"HUM", "Humanities", "মানবিক", "C", []string{"ARTS", "HUMANITIES", "HUM"}},
}

func groupSpecOf(code string) (groupSpec, bool) {
	for _, g := range groupSpecs {
		if g.code == code {
			return g, true
		}
	}
	return groupSpec{}, false
}

// religionSubjects are the religion options a student chooses between. They
// are taught as combined lessons, so one lesson gathers a whole class's
// students of one faith.
var religionSubjects = []string{"111", "112"}

func isReligionSubject(code string) bool {
	for _, c := range religionSubjects {
		if c == code {
			return true
		}
	}
	return false
}

// classSubjectSpec is one subject a class should teach.
type classSubjectSpec struct {
	code string
	// periods a week, per section.
	periods int
	// fourth marks a fourth-subject option: chosen per student and taught
	// as a combined lesson across the class.
	fourth bool
	// groups are the streams that take it; empty means the whole class.
	groups []string
}

// classSpec is one class of the school.
type classSpec struct {
	grade int
	// name and bnName are only used when the class has to be created; an
	// existing class keeps the name the school gave it.
	name, bnName string
	order        int
	groups       bool
	sections     []string
	subjects     []classSubjectSpec
}

// junior subjects: classes 6 to 8 have no streams, so every lesson but
// religion and the fourth subject is an ordinary section lesson.
//
// 26 ordinary periods, two combined religion periods and one combined
// fourth-subject period: 29 of the 35 the week holds.
func juniorSubjects() []classSubjectSpec {
	return []classSubjectSpec{
		{code: "101", periods: 3}, {code: "102", periods: 2},
		{code: "107", periods: 3}, {code: "108", periods: 2},
		{code: "109", periods: 5}, {code: "127", periods: 4},
		{code: "150", periods: 3}, {code: "154", periods: 2},
		{code: "147", periods: 1}, {code: "148", periods: 1},
		{code: "111", periods: 2}, {code: "112", periods: 2},
		{code: "134", periods: 1, fourth: true},
		{code: "151", periods: 1, fourth: true},
	}
}

// Class 9 keeps the national pattern: a common core, the stream's own
// subjects, and a fourth subject chosen inside the stream. 25 to 30 ordinary
// periods a section, plus two religion periods and one fourth-subject
// period.
func classNineSubjects() []classSubjectSpec {
	sci, bus, hum := []string{"SCI"}, []string{"BUS"}, []string{"HUM"}
	busHum := []string{"BUS", "HUM"}
	return []classSubjectSpec{
		{code: "101", periods: 3}, {code: "102", periods: 2},
		{code: "107", periods: 3}, {code: "108", periods: 2},
		{code: "109", periods: 5}, {code: "154", periods: 2},
		{code: "111", periods: 2}, {code: "112", periods: 2},
		{code: "136", periods: 3, groups: sci}, {code: "137", periods: 3, groups: sci},
		{code: "150", periods: 2, groups: sci},
		{code: "127", periods: 2, groups: busHum},
		{code: "141", periods: 2, groups: busHum},
		{code: "146", periods: 3, groups: bus}, {code: "152", periods: 3, groups: bus},
		{code: "140", periods: 3, groups: hum}, {code: "153", periods: 3, groups: hum},
		{code: "134", periods: 1, fourth: true},
		{code: "138", periods: 1, fourth: true, groups: sci},
		{code: "139", periods: 1, fourth: true, groups: sci},
		{code: "151", periods: 1, fourth: true, groups: busHum},
	}
}

// Class 10 teaches the stream's full subject list — the fourth subject of
// class 9 becomes a taught subject — so its periods are shorter.
func classTenSubjects() []classSubjectSpec {
	sci, bus, hum := []string{"SCI"}, []string{"BUS"}, []string{"HUM"}
	busHum := []string{"BUS", "HUM"}
	return []classSubjectSpec{
		{code: "101", periods: 2}, {code: "102", periods: 2},
		{code: "107", periods: 2}, {code: "108", periods: 2},
		{code: "109", periods: 4}, {code: "154", periods: 1},
		{code: "111", periods: 2}, {code: "112", periods: 2},
		{code: "136", periods: 2, groups: sci}, {code: "137", periods: 2, groups: sci},
		{code: "138", periods: 2, groups: sci}, {code: "139", periods: 2, groups: sci},
		{code: "150", periods: 2, groups: sci},
		{code: "110", periods: 1, groups: busHum},
		{code: "127", periods: 2, groups: busHum},
		{code: "134", periods: 1, groups: busHum},
		{code: "141", periods: 2, groups: busHum},
		{code: "151", periods: 1, groups: busHum},
		{code: "143", periods: 2, groups: bus}, {code: "146", periods: 2, groups: bus},
		{code: "152", periods: 2, groups: bus},
		{code: "140", periods: 2, groups: hum}, {code: "153", periods: 2, groups: hum},
	}
}

var classSpecs = []classSpec{
	{grade: 6, name: "Class Six", bnName: "ষষ্ঠ শ্রেণি", order: 1, sections: []string{"A", "B"}, subjects: juniorSubjects()},
	{grade: 7, name: "Class Seven", bnName: "সপ্তম শ্রেণি", order: 2, sections: []string{"A", "B"}, subjects: juniorSubjects()},
	{grade: 8, name: "Class Eight", bnName: "অষ্টম শ্রেণি", order: 3, sections: []string{"A", "B"}, subjects: juniorSubjects()},
	{grade: 9, name: "Class Nine", bnName: "নবম শ্রেণি", order: 4, groups: true, sections: []string{"A", "B", "C"}, subjects: classNineSubjects()},
	{grade: 10, name: "Class Ten", bnName: "দশম শ্রেণি", order: 5, groups: true, sections: []string{"A", "B", "C"}, subjects: classTenSubjects()},
}

func classSpecOf(grade int) (classSpec, bool) {
	for _, c := range classSpecs {
		if c.grade == grade {
			return c, true
		}
	}
	return classSpec{}, false
}

// studentsPerSection is how many pupils a section should hold. A section
// that already holds fewer is topped up; one that holds more is left alone.
const studentsPerSection = 28

// roomSpec is a room the routine may use. Capacity is needed before a
// combined lesson may be placed there.
type roomSpec struct {
	name, bn, kind string
	capacity       int
}

// Twelve classrooms for the twelve sections, two halls big enough for a
// whole class's religion lesson, and four more rooms for the parallel
// fourth-subject lessons.
var roomSpecs = []roomSpec{
	{"Room 601", "কক্ষ ৬০১", "classroom", 40},
	{"Room 602", "কক্ষ ৬০২", "classroom", 40},
	{"Room 701", "কক্ষ ৭০১", "classroom", 40},
	{"Room 702", "কক্ষ ৭০২", "classroom", 40},
	{"Room 801", "কক্ষ ৮০১", "classroom", 40},
	{"Room 802", "কক্ষ ৮০২", "classroom", 40},
	{"Room 901", "কক্ষ ৯০১", "classroom", 40},
	{"Room 902", "কক্ষ ৯০২", "classroom", 40},
	{"Room 903", "কক্ষ ৯০৩", "classroom", 40},
	{"Room 1001", "কক্ষ ১০০১", "classroom", 40},
	{"Room 1002", "কক্ষ ১০০২", "classroom", 40},
	{"Room 1003", "কক্ষ ১০০৩", "classroom", 40},
	{"Room 101", "কক্ষ ১০১", "classroom", 40},
	{"Room 102", "কক্ষ ১০২", "classroom", 40},
	{"Science Laboratory", "বিজ্ঞান গবেষণাগার", "lab", 45},
	{"Computer Laboratory", "কম্পিউটার গবেষণাগার", "lab", 45},
	{"Library Hall", "গ্রন্থাগার কক্ষ", "hall", 60},
	{"Assembly Hall", "সমাবেশ কক্ষ", "hall", 120},
}

// cohortRooms are the rooms the parallel combined lessons of one class use.
// The bigger faith sits in the Assembly Hall; the fourth-subject lessons use
// the two laboratories and two spare ground-floor rooms. Classes never keep
// the same slot for a combined lesson, so these rooms never clash.
var religionRooms = map[string]string{"111": "Assembly Hall", "112": "Library Hall"}
var fourthRooms = []string{"Science Laboratory", "Computer Laboratory", "Room 101", "Room 102"}

// staffSpec is one member of staff. Subjects are the codes they may teach;
// the routine allocates class subjects among the qualified teachers so that
// the weekly load is spread and nobody exceeds five periods on a day.
type staffSpec struct {
	code        string
	en, bn      string
	role        string // head_teacher, teacher or accountant
	designation string
	kind        string // teacher or non_teaching
	joined      string
	quals       []string
	// subjects are the NCTB codes this teacher may be given.
	subjects []string
}

// Twenty staff: a head teacher who keeps no timetable, an assistant head who
// teaches a light load, seventeen subject teachers and an accountant. The
// school runs twelve sections (three in each of classes 9 and 10), which is
// why there are more than the ten or so a two-section school would need.
var staffSpecs = []staffSpec{
	{
		code: "SHOW-H01", en: "Mahbubur Rahman", bn: "মাহবুবুর রহমান", role: "head_teacher",
		designation: "Head Teacher", kind: "teacher", joined: "2012-01-15",
		quals: []string{"M.A. in Bangla, University of Dhaka", "B.Ed., Institute of Education and Research"},
	},
	{
		code: "SHOW-A01", en: "Shahana Begum", bn: "শাহানা বেগম", role: "teacher",
		designation: "Assistant Head Teacher", kind: "teacher", joined: "2013-07-01",
		quals:    []string{"M.A. in History, Shahjalal University of Science and Technology", "B.Ed."},
		subjects: []string{"153", "147", "148"},
	},
	{
		code: "SHOW-T01", en: "Nasrin Akter", bn: "নাসরিন আক্তার", role: "teacher",
		designation: "Senior Teacher (Bangla)", kind: "teacher", joined: "2014-02-10",
		quals:    []string{"M.A. in Bangla, Shahjalal University of Science and Technology", "B.Ed."},
		subjects: []string{"101", "102"},
	},
	{
		code: "SHOW-T02", en: "Jahangir Alam", bn: "জাহাঙ্গীর আলম", role: "teacher",
		designation: "Assistant Teacher (Bangla)", kind: "teacher", joined: "2016-06-01",
		quals:    []string{"M.A. in Bangla, University of Chittagong"},
		subjects: []string{"101", "102"},
	},
	{
		code: "SHOW-T03", en: "Rumana Parvin", bn: "রুমানা পারভীন", role: "teacher",
		designation: "Assistant Teacher (Bangla and Arts)", kind: "teacher", joined: "2018-01-20",
		quals:    []string{"M.A. in Bangla, National University", "Diploma in Fine Arts"},
		subjects: []string{"101", "102", "148"},
	},
	{
		code: "SHOW-T04", en: "Shafiqul Islam", bn: "শফিকুল ইসলাম", role: "teacher",
		designation: "Senior Teacher (English)", kind: "teacher", joined: "2013-09-05",
		quals:    []string{"M.A. in English, University of Dhaka", "B.Ed."},
		subjects: []string{"107", "108"},
	},
	{
		code: "SHOW-T05", en: "Tahmina Yasmin", bn: "তাহমিনা ইয়াসমিন", role: "teacher",
		designation: "Assistant Teacher (English)", kind: "teacher", joined: "2017-03-12",
		quals:    []string{"M.A. in English, Shahjalal University of Science and Technology"},
		subjects: []string{"107", "108"},
	},
	{
		code: "SHOW-T06", en: "Abdul Mannan", bn: "আব্দুল মান্নান", role: "teacher",
		designation: "Assistant Teacher (English and Physical Education)", kind: "teacher", joined: "2015-08-18",
		quals:    []string{"B.A. (Hons) in English, National University", "B.P.Ed."},
		subjects: []string{"107", "108", "147"},
	},
	{
		code: "SHOW-T07", en: "Mizanur Rahman", bn: "মিজানুর রহমান", role: "teacher",
		designation: "Senior Teacher (Mathematics)", kind: "teacher", joined: "2012-11-02",
		quals:    []string{"M.Sc. in Mathematics, Shahjalal University of Science and Technology", "B.Ed."},
		subjects: []string{"109"},
	},
	{
		code: "SHOW-T08", en: "Farhana Hoque", bn: "ফারহানা হক", role: "teacher",
		designation: "Assistant Teacher (Mathematics)", kind: "teacher", joined: "2019-01-06",
		quals:    []string{"M.Sc. in Mathematics, University of Rajshahi"},
		subjects: []string{"109"},
	},
	{
		code: "SHOW-T09", en: "Sujit Kumar Das", bn: "সুজিত কুমার দাস", role: "teacher",
		designation: "Assistant Teacher (Mathematics)", kind: "teacher", joined: "2016-02-14",
		quals:    []string{"M.Sc. in Mathematics, University of Chittagong", "B.Ed."},
		subjects: []string{"109", "139"},
	},
	{
		code: "SHOW-T10", en: "Nazma Khatun", bn: "নাজমা খাতুন", role: "teacher",
		designation: "Senior Teacher (Science)", kind: "teacher", joined: "2014-07-21",
		quals:    []string{"M.Sc. in Zoology, Shahjalal University of Science and Technology", "B.Ed."},
		subjects: []string{"127", "151"},
	},
	{
		code: "SHOW-T11", en: "Sultana Razia", bn: "সুলতানা রাজিয়া", role: "teacher",
		designation: "Assistant Teacher (Science and Biology)", kind: "teacher", joined: "2018-08-11",
		quals:    []string{"M.Sc. in Botany, University of Rajshahi"},
		subjects: []string{"127", "138"},
	},
	{
		code: "SHOW-T12", en: "Kamrul Hasan", bn: "কামরুল হাসান", role: "teacher",
		designation: "Assistant Teacher (Physics and Chemistry)", kind: "teacher", joined: "2017-09-01",
		quals:    []string{"M.Sc. in Physics, University of Dhaka"},
		subjects: []string{"136", "137"},
	},
	{
		code: "SHOW-T13", en: "Anwar Hossain", bn: "আনোয়ার হোসেন", role: "teacher",
		designation: "Senior Teacher (Social Science)", kind: "teacher", joined: "2013-03-25",
		quals:    []string{"M.S.S. in Political Science, University of Dhaka", "B.Ed."},
		subjects: []string{"150", "110"},
	},
	{
		code: "SHOW-T14", en: "Mahmuda Khanam", bn: "মাহমুদা খানম", role: "teacher",
		designation: "Assistant Teacher (Social Science)", kind: "teacher", joined: "2019-07-15",
		quals:    []string{"M.S.S. in Sociology, University of Rajshahi"},
		subjects: []string{"150", "140"},
	},
	{
		code: "SHOW-T15", en: "Shahnaz Begum", bn: "শাহনাজ বেগম", role: "teacher",
		designation: "Assistant Teacher (Business Studies)", kind: "teacher", joined: "2017-07-02",
		quals:    []string{"M.B.A. in Accounting, Shahjalal University of Science and Technology"},
		subjects: []string{"146", "152", "143", "141"},
	},
	{
		code: "SHOW-T16", en: "Rezaul Karim", bn: "রেজাউল করিম", role: "teacher",
		designation: "Assistant Teacher (ICT)", kind: "teacher", joined: "2018-02-05",
		quals:    []string{"B.Sc. in Computer Science and Engineering, Metropolitan University"},
		subjects: []string{"154"},
	},
	{
		code: "SHOW-T17", en: "Mufti Habibur Rahman", bn: "মুফতি হাবিবুর রহমান", role: "teacher",
		designation: "Assistant Teacher (Islamic Studies)", kind: "teacher", joined: "2015-01-11",
		quals:    []string{"Kamil in Hadith, Islamic Arabic University", "Diploma in Computer Science"},
		subjects: []string{"111", "154"},
	},
	{
		code: "SHOW-T18", en: "Gopal Chandra Roy", bn: "গোপাল চন্দ্র রায়", role: "teacher",
		designation: "Assistant Teacher (Hindu Religion and Agriculture)", kind: "teacher", joined: "2016-09-19",
		quals:    []string{"M.A. in Sanskrit, University of Chittagong", "B.Ed."},
		subjects: []string{"112", "134"},
	},
	{
		code: "SHOW-S01", en: "Nurul Amin", bn: "নুরুল আমিন", role: "accountant",
		designation: "Accountant", kind: "non_teaching", joined: "2016-04-03",
		quals: []string{"M.Com. in Accounting, National University"},
	},
}

// combinedKind marks why a class period is kept for combined lessons.
type combinedKind int

const (
	notCombined combinedKind = iota
	religionPeriod
	fourthPeriod
)

// combinedSlotsFor are the slots of the weekly grid (day*periodsPerDay +
// period) a class keeps for its combined lessons. Every class keeps
// different slots, so the halls, the laboratories and the religion teachers
// are never wanted in two places at once.
func combinedSlotsFor(grade int) map[int]combinedKind {
	out := map[int]combinedKind{}
	switch grade {
	case 6:
		out[slotAt(0, 5)] = religionPeriod
		out[slotAt(2, 5)] = religionPeriod
		out[slotAt(0, 6)] = fourthPeriod
	case 7:
		out[slotAt(1, 5)] = religionPeriod
		out[slotAt(3, 5)] = religionPeriod
		out[slotAt(1, 6)] = fourthPeriod
	case 8:
		out[slotAt(2, 6)] = religionPeriod
		out[slotAt(4, 5)] = religionPeriod
		out[slotAt(2, 4)] = fourthPeriod
	case 9:
		out[slotAt(0, 4)] = religionPeriod
		out[slotAt(3, 6)] = religionPeriod
		out[slotAt(3, 4)] = fourthPeriod
	case 10:
		out[slotAt(1, 4)] = religionPeriod
		out[slotAt(4, 6)] = religionPeriod
	}
	return out
}

func slotAt(day, period int) int { return day*periodsPerDay + period }

// periodTimes returns the start and end of a period as "HH:MM", matching the
// grid the class planner builds from the day configuration.
func periodTimes(period int) (string, string) {
	start := 8 * 60
	at := start + period*periodMinutes
	if period >= 4 { // after the tiffin break
		at += breakMinutes
	}
	return clockOf(at), clockOf(at + periodMinutes)
}

func clockOf(m int) string {
	return string([]byte{byte('0' + m/600%10), byte('0' + m/60%10), ':', byte('0' + m%60/10), byte('0' + m%60%10)})
}
