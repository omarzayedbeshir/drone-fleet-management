# Usability Assessment

Owner: Seif Eldine
Sprint: 3 (App and release)
Build assessed: `seif/arabic-rtl` (Hamza-Sprint2-3 plus Arabic/RTL)

## 1. Goal

Check that a fleet manager can complete the main tasks of AeroSync in English and in Arabic, that the interface meets WCAG 2.1 AA on the checked screens, and that it works on a desktop and on a phone-sized screen.

## 2. Method

| Part | What was done | Tool |
|---|---|---|
| Heuristic review | Every screen reviewed against Nielsen's 10 usability heuristics, in English and Arabic | Manual review |
| Accessibility audit | Automated WCAG 2.0 A, 2.0 AA and 2.1 AA rules | axe-core 4 in headless Chrome |
| Layout check | Desktop 1280 × 900 and phone 390 × 844, both languages | Headless Chrome screenshots |
| Task-based test | Five tasks with think-aloud, timed, followed by the System Usability Scale (SUS) | Moderated sessions (section 6) |

## 3. Accessibility results

| Screen | English | Arabic |
|---|---|---|
| Sign in | 0 violations | 0 violations |
| Drone registry (fleet manager) | 0 violations | 0 violations |

Already in place and confirmed during the review: form fields have visible labels, status messages use `role="status"` and errors use `role="alert"`, dialogs trap focus, the map has a keyboard-accessible list of aircraft, and `lang`/`dir` are set on the page so screen readers read Arabic correctly.

## 4. Findings

Severity uses Nielsen's scale: 1 cosmetic, 2 minor, 3 major, 4 catastrophic.

| ID | Screen | Finding | Heuristic | Severity | Status |
|---|---|---|---|---|---|
| U1 | Whole app | No way to use the app in Arabic | Flexibility and efficiency of use | 3 | Fixed: Arabic catalogue, RTL layout and language switch |
| U2 | Drone registry | "Unknown" date shown in English while the interface is in Arabic | Consistency and standards | 2 | Fixed |
| U3 | Fleet Q&A | Daily-limit reset message always in English | Consistency and standards | 2 | Fixed: new message `question_limit_resets` in both languages |
| U4 | All dates | Dates followed the browser language, not the language chosen in the app | Consistency and standards | 2 | Fixed: dates follow the chosen language, with Latin digits in Arabic so serial numbers, counters and dates use the same digits |
| U5 | Map | Map controls must not mirror in Arabic | Match between system and real world | 2 | Fixed: map area stays left-to-right, the side panel follows the page direction |
| U6 | Header | Header divider and spacing stayed on the left in Arabic | Aesthetic and minimalist design | 1 | Fixed: CSS changed to logical properties (`inline-start`/`inline-end`) |
| U7 | Reports | PDF export shows Arabic names as code points | Error prevention | 2 | Open: the screen already warns users; CSV keeps Arabic text. Needs a PDF font with Arabic glyphs |
| U8 | Audit history | CSV column headers stay in English | Consistency and standards | 1 | Accepted: export files are read by tools and other teams, so stable English headers are kept |

## 5. Layout results

| Width | English | Arabic |
|---|---|---|
| 1280 px | Header, tabs, filters and table aligned | Fully mirrored, numbers and serials stay left-to-right |
| 390 px | Tabs wrap, filters stack, table scrolls | Same, mirrored |

## 6. Task-based test

Participants: 3 to 5 people who have not used AeroSync, signed in as a fleet manager on the demo data. Each session takes about 15 minutes. The moderator reads the task, does not help, and notes time, errors and comments.

| # | Task | Success means |
|---|---|---|
| T1 | Sign in and switch the interface to Arabic | Arabic registry shown, layout right-to-left |
| T2 | Register a new drone named "Falcon 2" | Drone appears in the registry with status Unknown |
| T3 | Find the drone with serial number SN-001 using the search | Only that drone listed |
| T4 | Schedule a mission for tomorrow 10:00–11:00 | Mission listed as Scheduled |
| T5 | Download the audit history as CSV | File downloaded |

Results:

| Participant | T1 | T2 | T3 | T4 | T5 | SUS score | Main comment |
|---|---|---|---|---|---|---|---|
| P1 | | | | | | | |
| P2 | | | | | | | |
| P3 | | | | | | | |

Record each task as success / success with help / fail, with the time in seconds.

SUS questionnaire, answered 1 (strongly disagree) to 5 (strongly agree):

1. I think that I would like to use this system frequently.
2. I found the system unnecessarily complex.
3. I thought the system was easy to use.
4. I think that I would need the support of a technical person to be able to use this system.
5. I found the various functions in this system were well integrated.
6. I thought there was too much inconsistency in this system.
7. I would imagine that most people would learn to use this system very quickly.
8. I found the system very cumbersome to use.
9. I felt very confident using the system.
10. I needed to learn a lot of things before I could get going with this system.

Score: for odd items subtract 1 from the answer, for even items subtract the answer from 5, add the ten results and multiply by 2.5. A score above 68 is above average.

## 7. Automated checks that protect these results

| Test file | What it protects |
|---|---|
| `frontend/src/locales/locales.test.ts` | Every English message has an Arabic message, placeholders and joining spaces are kept, no sentence left untranslated, language choice, direction, date language |
| `frontend/src/LanguageSwitch.test.tsx` | Language button in both directions, sign-in page rendered in Arabic |
