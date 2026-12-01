# Usability Assessment

Owner: Seif Eldine
Sprint: 3 (App and release)
Build assessed: `seif/arabic-rtl`, then re-checked on `main` after the final integration (see section 3)

## 1. Goal

Check that a fleet manager can complete the main tasks of AeroSync in English and in Arabic, that the interface meets WCAG 2.1 AA on the checked screens, and that it works on a desktop and on a phone-sized screen.

## 2. Method

| Part | What was done | Tool |
|---|---|---|
| Heuristic review | Every screen reviewed against Nielsen's 10 usability heuristics, in English and Arabic | Manual review |
| Accessibility audit | Automated WCAG 2.0 A, 2.0 AA and 2.1 AA rules | axe-core 4 in headless Chrome |
| Layout check | Desktop 1280 × 900 and phone 390 × 844, both languages | Headless Chrome screenshots |
| Task-based test | Planned for the next release (section 6) | Moderated sessions with SUS |

## 3. Accessibility results

| Screen | English | Arabic |
|---|---|---|
| Sign in | 0 violations | 0 violations |
| Drone registry (fleet manager) | 0 violations | 0 violations |

Re-check on `main` after the final integration (real API and database, Arabic interface): 19 screens across the fleet manager, pilot and maintenance technician roles, including the new maintenance, reports and missions screens. Every screen was right-to-left and had 0 axe violations. Remaining English text was limited to the "English" language button, time zone names such as Africa/Cairo, and stored audit values (`created`, `drone`), which are recorded data rather than interface text.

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

## 6. Task-based test (planned for the next release)

Moderated sessions with real users were not run in this sprint. The assessment above is based on the heuristic review, the automated accessibility audit and the layout check. The plan for the next release:

- Participants: 3 to 5 people who have not used AeroSync, signed in as a fleet manager on demo data, about 15 minutes each.
- The moderator reads one task at a time, does not help, and records success, time in seconds and comments.
- After the tasks, each participant fills in the System Usability Scale (SUS). A score above 68 is above average.

| # | Task | Success means |
|---|---|---|
| T1 | Sign in and switch the interface to Arabic | Arabic registry shown, layout right-to-left |
| T2 | Register a new drone named "Falcon 2" | Drone appears in the registry with status Unknown |
| T3 | Find the drone with serial number SN-001 using the search | Only that drone listed |
| T4 | Schedule a mission for tomorrow 10:00–11:00 | Mission listed as Scheduled |
| T5 | Download the audit history as CSV | File downloaded |

## 7. Automated checks that protect these results

| Test file | What it protects |
|---|---|
| `frontend/src/locales/locales.test.ts` | Every English message has an Arabic message, placeholders and joining spaces are kept, no sentence left untranslated, language choice, direction, date language |
| `frontend/src/LanguageSwitch.test.tsx` | Language button in both directions, sign-in page rendered in Arabic |
