# FDA-PH Licence & Renewal Tracker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer and worked example: **<https://sreenivas-sadhu-prabhakara.github.io/fda-ph-license-renewal-tracker/>**

---

## What it does

A Philippine pharmacy, diagnostic laboratory or clinic holds licences from five different offices on four different renewal cycles. Nobody loses the licence they think about; they lose the one nobody was watching. This keeps them all in one register on your own machine and answers the question that matters on a Monday morning: **what lapses next, and what day do I actually have to be at a counter?**

- **A dashboard, worst first.** Lapsed at the top. A licence is valid through the whole of its expiry date, so the expiry day itself reads nought days left; the day after it reads `LAPSED` and says how long for. **A lapsed licence is never reported as "0 days left."**
- **Renewal alerts at 90, 60 and 30 days** before expiry — or whatever windows you set. They are this tool's convention, not anybody's rule.
- **The day you can actually act.** The expiry date on a licence never moves because an office is shut. The day to lodge by does: off Saturdays, Sundays and the non-working days you entered, with the date it moved from and the reason shown beside it, and the *working* days you have left counted.
- **Four renewal cadences.** Anniversary (FDA LTO, DOH primary care facility licence), calendar year (mayor's permit), a fixed annual deadline that is not the expiry (20 January, under RA 7160 s. 167), and perpetual (SEC registration under RA 11232 s. 11).
- **Renewals lodged but not granted.** The state these licences spend weeks in. Recorded, shown, and **never** treated as making the licence valid.
- **Reminders prepared, never sent.** The tool writes the message and hands you a `mailto:` or `sms:` link. You send it. It shows as *prepared* until you come back and say you sent it.
- **A document vault**, local only, with filenames that identify nothing.
- **A renewal checklist** per licence, and a history of the terms each row has run through.

## Who it's for

Philippine community pharmacies and drugstores, diagnostic and clinical laboratories, clinics, birthing homes, dental and veterinary practices, drug distributors and medical-device dealers — the operators without a compliance officer, where the person who renews the licences also runs the counter.

One register is one location. A second branch is a second set of licences on its own dates: run a second copy against a second data file (`-data`).

## The named rules it implements

| Rule | Instrument | How the tool uses it |
|---|---|---|
| Local taxes, fees and charges accrue 1 January and are payable within the first twenty days of January, or of each quarter | **Local Government Code of 1991 (Republic Act No. 7160), ss. 166–167** | The mayor's-permit renewal deadline: a fixed 20 January, editable, because a sanggunian may extend it by ordinance |
| No city or municipality may issue a business permit without a barangay clearance | **Republic Act No. 7160, s. 152** | Why the barangay clearance is on the starting list, stated on the entry |
| The barangay clearance for a business is applied for, issued and paid at the city or municipality, not at the barangay | **Ease of Doing Business Act (Republic Act No. 11032), s. 11(f)**, 2018. [Official primer](https://www.philhealth.gov.ph/arta/eodb/EODB_PrimerRA11032.pdf), checked 22 December 2026 | The office, note and checklist on the barangay clearance entry |
| A primary care facility licence is valid for three years; renewals follow the yearly cut-off dates of AO No. 2019-0004 | **DOH Administrative Order No. 2020-0047, s. VII.C**, 2020. [Text](https://law.upd.edu.ph/wp-content/uploads/2020/12/DOH-Administrative-Order-No-2020-0047.pdf), checked 22 December 2026 | The DOH primary care facility entry: 36 months. The cut-off dates are not in the tool |
| Surcharge ≤ 25 %, interest ≤ 2 % a month on the unpaid amount including the surcharge, for ≤ 36 months | **Republic Act No. 7160, s. 168** | Quoted as the statutory **ceilings** on the mayor's-permit entry. The tool prices nothing and holds no rate |
| The FDA issues the Licence to Operate | **Food and Drug Administration Act of 2009 (Republic Act No. 9711)** | The FDA LTO entry. **No validity period is shipped** — see below |
| A corporation has perpetual existence unless its articles provide otherwise | **Revised Corporation Code of the Philippines (Republic Act No. 11232), s. 11** | The SEC row does not lapse. Its reportorial filings are not expiry dates and are not tracked here |
| A clinical laboratory is regulated under | **Republic Act No. 4688** | Named on the DOH facility entry; other facility types have their own issuances |
| A sole proprietorship registers a trading name | **Act No. 3883, the Business Name Law, as amended** | The DTI business name entry |
| A pharmacy operates under a registered pharmacist | **Philippine Pharmacy Act (Republic Act No. 10918)** | Why a PRC registration is on the list at all |
| The ₱500 BIR annual registration fee was removed | **Ease of Paying Taxes Act (Republic Act No. 11976)** | Stated on the BIR entry, which does not expire |

Every figure in the tool lives in one file, `internal/licences/params.go`, with what it rests on written beside it.

## Install and run

One binary, nothing outside the Go standard library. Go 1.25 or later.

```sh
go build -o fda-ph-license-renewal-tracker .
./fda-ph-license-renewal-tracker

# or straight from source
go run .

# a different port, or a second data file for a second branch
./fda-ph-license-renewal-tracker -addr 127.0.0.1:8271 -data ~/cubao-branch.json

# the gates this repository is held to
gofmt -l .
go vet ./...
go test ./...
```

Then open <http://127.0.0.1:8270/>. It binds to the loopback address and is not reachable from your network unless you deliberately change `-addr`.

Start under **Settings & data**: add the shipped starting entries, delete the ones that do not apply to you, type in the dates from your own papers, and confirm each row's figures with the office named against it.

## Where your data lives, and who can read it

Two things, both on this machine, both created only once you save something:

| | Path | Mode |
|---|---|---|
| The register | the `-data` file, default `./fda-ph-license-renewal-tracker-data.json` | `0600` |
| The document vault | a folder beside it, the data file's name + `-vault` | `0700`, each file `0600` |

**Who can read them: the user account that runs the tool, anyone with administrator or root access to this machine, and anyone holding an unencrypted backup or disk image of it. Nobody else — there is no server, no account and no sync.** If the vault holds identity documents, encrypt the disk and encrypt the backup.

**Nothing identifying is ever written to a filename or a log.** A stored document is named by a random identifier plus its extension: not the licence number, not the holder's name, not the title you gave it, not the date. The title lives in the data file. The tool prints its listening address and its two paths at startup and **logs nothing else for the whole of its run** — no request, no licence, no person, no document. Downloads from the vault are served under the same opaque filename.

Each document carries a **SHA-256 checksum** and a check that re-reads the file and compares, so you can tell whether the file in the vault is the one you put there. That is a checksum of one file: there is no hash chain over the vault and **this tool does not claim to be tamper-evident**.

Both the register and the vault are in `.gitignore`. Do not commit them.

## Scope and accuracy — what it does NOT do

**It does not tell you whether you may trade, whether you are compliant, or whether you need a particular licence.** Those are questions for the office named against the row. A starting entry you have not added is shown as a gap, which is a prompt to decide — never a finding that you are breaking the law.

**It ships no FDA Licence to Operate validity period, deliberately.** The figures in circulation contradict each other — two years then five, three then six by enterprise size, five then ten — and we could not establish which is current. So the tool asserts none of them and will not work an LTO expiry date out for you at all. Type in the dates printed on your own licence. An authoritative-looking wrong date is worse than an empty field.

**Several other figures are shipped unverified, and they block.** The DTI five years, the PRC three years, the calendar-year cycle of a mayor's permit. A row relying on any of them is stamped `DRAFT` — on the dashboard, in the row's label, and in the subject line and body of every reminder written from it. The only things that lift the stamp are ticking *"I have confirmed these figures with the office"* on that row, or typing your own figure in. Record a granted renewal on a row whose period is still unsourced and it goes back to `DRAFT`.

**It ships a period for one DOH licence only.** A primary care facility licence lasts three years. For a clinical laboratory, birthing home, hospital or any other DOH facility we could not source the period, so the tool ships none: type in the date on the licence.

**Changed on 22 December 2026.** Earlier versions suggested 31 December of the issue year for every DOH facility licence, and sent you to the barangay for the barangay clearance. A row you already saved is not changed by itself: the dashboard names it as out of date and offers the correction as a button. A DOH row that still ends on that 31 December stays named and `DRAFT` until you type the date printed on the licence or confirm the row.

**It ships no holiday list.** Philippine regular and special non-working days are proclaimed year by year and local holidays are declared by your own city; no shipped list would be right for your year and your city. Enter the ones that affect you, each with the proclamation or ordinance you read it in. Saturdays and Sundays are the only closed days assumed, and both are editable.

**It ships no fee, and prices nothing.** A mayor's permit is assessed from your own declared gross receipts; FDA and DOH fees are set by circular and administrative order. You type in what you were assessed and the tool adds it up. Amounts are held as integer **centavos**, never as binary floats, with the peso sign shown beside every figure.

**Which way a deadline moves off a closed day is this tool's own convention**, not a rule it found anywhere. It moves the date *back* to the last working day before, because acting early cannot make you late. Switch it to the next working day after only if the office has told you it honours deadlines that way.

**It sends nothing.** There is no mail server, no SMS gateway, no account and **no outbound network call of any kind** — no telemetry, no update check, no third-party script or font, and no connection to any government portal. "Prepared" and "sent" are different words on the screen and the tool only ever writes the first one itself.

**It does not track filings or returns.** An SEC registration and a BIR certificate of registration are lost through the filings they owe, not through an expiry date. Those belong in your accounting calendar.

**It is not an append-only statutory register.** It is the operator's own tracker; the licences themselves are the record. Editing a row is allowed, and renewing one keeps the term it replaced in that row's history.

## Licence

MIT — see [LICENSE](LICENSE).
