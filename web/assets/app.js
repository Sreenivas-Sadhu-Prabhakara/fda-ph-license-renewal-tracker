/* FDA-PH Licence & Renewal Tracker — the local interface.
 *
 * It talks to /api on the same loopback address the page was served from and
 * nowhere else. There is no third-party script, no font, no analytics and no
 * outbound request of any kind. Every string the server sends is put on the
 * page with textContent, never innerHTML, so a licence name with an ampersand
 * in it stays a licence name.
 */
(function () {
  "use strict";

  var state = null;   // /api/state
  var board = null;   // /api/dashboard
  var flashTimer = null;

  // ---------- plumbing ----------

  function $(id) { return document.getElementById(id); }

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) { node.className = className; }
    if (text !== undefined && text !== null) { node.textContent = String(text); }
    return node;
  }

  function clear(node) { while (node.firstChild) { node.removeChild(node.firstChild); } }

  function flash(message, level) {
    var box = $("flash");
    box.textContent = message;
    box.setAttribute("data-level", level || "");
    box.hidden = false;
    if (flashTimer) { window.clearTimeout(flashTimer); }
    flashTimer = window.setTimeout(function () { box.hidden = true; }, 9000);
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return window.fetch(path, options).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (payload) {
        if (!response.ok) {
          throw new Error(payload.error || ("the tool refused that (" + response.status + ")"));
        }
        return payload;
      });
    });
  }

  function fail(err) { flash(err.message || String(err), "bad"); }

  function asOf() { return $("asof").value || ""; }

  function num(id) {
    var raw = parseInt($(id).value, 10);
    return isNaN(raw) ? 0 : raw;
  }

  // ---------- loading ----------

  function reload() {
    return Promise.all([
      api("GET", "/api/state"),
      api("GET", "/api/dashboard?asOf=" + encodeURIComponent(asOf()))
    ]).then(function (both) {
      state = both[0];
      board = both[1];
      render();
    }).catch(fail);
  }

  function reloadBoard() {
    return api("GET", "/api/dashboard?asOf=" + encodeURIComponent(asOf())).then(function (payload) {
      board = payload;
      renderBoard();
    }).catch(fail);
  }

  // ---------- the dashboard ----------

  function countCard(n, label, tone) {
    var card = el("div", "c" + (tone ? " " + tone : ""));
    card.appendChild(el("div", "n", n));
    card.appendChild(el("div", "l", label));
    return card;
  }

  function chip(status) {
    var node = el("span", "chip " + (status.colour || ""));
    node.appendChild(document.createTextNode(status.level));
    return node;
  }

  function renderCounts() {
    var strip = $("board-counts");
    clear(strip);
    var c = board.counts;
    strip.appendChild(countCard(c.lapsed, "lapsed", "red"));
    strip.appendChild(countCard(c.urgent, "final window", "red"));
    strip.appendChild(countCard(c.warn + c.notice, "earlier windows", "amber"));
    strip.appendChild(countCard(c.unknown, "no date", "amber"));
    strip.appendChild(countCard(c.ok, "in order", "green"));
    strip.appendChild(countCard(c.perpetual, "no expiry", "grey"));
    strip.appendChild(countCard(c.filed, "lodged", "grey"));
    strip.appendChild(countCard(c.draft, "draft", c.draft > 0 ? "amber" : "grey"));

    var banner = $("draft-banner");
    clear(banner);
    if (c.draft > 0) {
      var box = el("div", "cycle-warn");
      box.appendChild(el("strong", null, "DRAFT. "));
      box.appendChild(document.createTextNode(
        c.draft + " of " + c.total + " rows rely on a figure this tool could not source. " +
        "Check each one against the office named against it and tick \"I have confirmed these figures\" on the row. " +
        "Until then this dashboard is a draft, every reminder written from those rows says so, and none of them is ready to file."));
      banner.appendChild(box);
    }
    board.rows.forEach(function (row) {
      if (!row.lawUpdate) { return; }
      var note = el("div", "cycle-warn");
      note.appendChild(el("strong", null, "Out of date: " + row.licence.label + ". "));
      note.appendChild(document.createTextNode(row.lawUpdate.text));
      var actions = el("div", "btnrow");
      row.lawUpdate.actions.forEach(function (action) {
        var take = el("button", "btn ghost", action.label);
        take.type = "button";
        take.addEventListener("click", function () {
          api("POST", "/api/law-update", { kind: row.licence.kind, code: action.code })
            .then(function (saved) {
              flash(saved.label + " updated. Check its dates against the paper.", "ok");
              return reload();
            }).catch(fail);
        });
        actions.appendChild(take);
      });
      note.appendChild(actions);
      banner.appendChild(note);
    });
    if (board.feesRecorded > 0) {
      var fees = el("p", "note");
      fees.appendChild(document.createTextNode(
        "Renewal fees recorded on these rows: ₱" + pesos(board.feesRecorded) +
        ". That is the total of what you typed in, not an assessment — a mayor's permit is assessed by your own city from your own declared gross receipts, and this tool does not compute it."));
      banner.appendChild(fees);
    }
  }

  function pesos(centavos) {
    var negative = centavos < 0;
    var n = Math.abs(centavos);
    var whole = Math.floor(n / 100);
    var rest = n % 100;
    var digits = String(whole).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    return (negative ? "-" : "") + digits + "." + (rest < 10 ? "0" : "") + rest;
  }

  function readyBar(row) {
    var wrap = el("span", "ready");
    var bar = el("span", "bar");
    var fill = el("i");
    var pct = row.readyOf > 0 ? Math.round((row.ready / row.readyOf) * 10) * 10 : 0;
    fill.className = "w" + pct;
    bar.appendChild(fill);
    wrap.appendChild(bar);
    wrap.appendChild(document.createTextNode(row.readyOf > 0 ? row.ready + "/" + row.readyOf : "—"));
    return wrap;
  }

  function renderBoard() {
    renderCounts();
    var body = $("board-table").tBodies[0];
    clear(body);
    $("board-empty").hidden = board.rows.length > 0;

    board.rows.forEach(function (row) {
      var licence = row.licence;
      var status = row.status;
      var tr = el("tr", status.level === "lapsed" ? "gone" : null);

      tr.appendChild(function () { var td = el("td"); td.appendChild(chip(status)); return td; }());

      var name = el("td");
      name.appendChild(el("strong", null, licence.label));
      name.appendChild(el("span", "sub2", status.label));
      if (licence.number) { name.appendChild(el("span", "sub2", "no. " + licence.number)); }
      tr.appendChild(name);

      var office = el("td", "auth");
      office.appendChild(document.createTextNode(licence.authority));
      if (licence.office) { office.appendChild(el("span", "sub2", licence.office)); }
      tr.appendChild(office);

      var expires = el("td", "mono");
      expires.appendChild(document.createTextNode(licence.expiresOn || (licence.cadence === "perpetual" ? "—" : "not recorded")));
      expires.appendChild(el("span", "sub2", licence.cadence));
      tr.appendChild(expires);

      var days = el("td", "num mono");
      if (status.lapsed) {
        days.appendChild(el("span", "neg", "lapsed " + status.daysLapsed + "d"));
      } else if (licence.cadence === "perpetual") {
        days.appendChild(document.createTextNode("—"));
      } else if (!licence.expiresOn) {
        days.appendChild(document.createTextNode("?"));
      } else {
        days.appendChild(document.createTextNode(String(status.daysLeft)));
      }
      tr.appendChild(days);

      var lodge = el("td", "mono");
      if (status.lodgeBy && status.lodgeBy.on) {
        lodge.appendChild(document.createTextNode(status.lodgeBy.on));
        if (status.lodgeBy.moved) {
          lodge.appendChild(el("span", "sub2", "moved from " + status.lodgeBy.wanted));
        }
        lodge.appendChild(el("span", "sub2", status.workingDaysToLodge + " working days"));
      } else {
        lodge.appendChild(document.createTextNode("—"));
      }
      tr.appendChild(lodge);

      tr.appendChild(function () { var td = el("td"); td.appendChild(readyBar(row)); return td; }());
      tr.appendChild(el("td", "mono", row.docs > 0 ? String(row.docs) : "—"));

      // The explanation row is built first so the Why button can hold on to
      // it directly rather than hunting for it in the table later.
      var explainRow = el("tr", "explain-row");
      explainRow.hidden = true;
      var cell = el("td");
      cell.colSpan = 9;
      var holder = el("div", "reasons-box");
      holder.appendChild(el("p", "action", status.action));
      var list = el("ul", "reasons");
      status.explain.forEach(function (line) { list.appendChild(el("li", null, line)); });
      holder.appendChild(list);
      holder.appendChild(confirmBox(licence, status));
      if (licence.checklist && licence.checklist.length > 0) {
        holder.appendChild(checklistSheet(licence));
      }
      if (licence.history && licence.history.length > 0) {
        var hist = el("p", "note");
        hist.appendChild(document.createTextNode("Earlier terms on this row: " + licence.history.map(function (p) {
          return (p.number || "no number") + " to " + (p.expiresOn || "no date");
        }).join("; ")));
        holder.appendChild(hist);
      }
      cell.appendChild(holder);
      explainRow.appendChild(cell);

      var acts = el("td", "acts");
      var why = el("button", null, "Why");
      why.type = "button";
      why.setAttribute("aria-expanded", "false");
      why.addEventListener("click", function () {
        explainRow.hidden = !explainRow.hidden;
        why.setAttribute("aria-expanded", explainRow.hidden ? "false" : "true");
      });
      acts.appendChild(why);

      var edit = el("button", null, "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { loadIntoForm(licence); });
      acts.appendChild(edit);

      var drop = el("button", "danger", "Remove");
      drop.type = "button";
      drop.addEventListener("click", function () {
        if (!window.confirm("Take " + licence.label + " off the register? Documents filed against it stay in the vault, unfiled.")) { return; }
        api("DELETE", "/api/licence?kind=" + encodeURIComponent(licence.kind))
          .then(function () { flash(licence.label + " is off the register.", "ok"); return reload(); })
          .catch(fail);
      });
      acts.appendChild(drop);
      tr.appendChild(acts);

      body.appendChild(tr);
      body.appendChild(explainRow);
    });

    renderGaps();
    var w = state ? state.windows : null;
    $("window-text").textContent = w ? [w.noticeDays, w.warnDays, w.urgentDays].join(", ") : "";
  }

  function confirmBox(licence, status) {
    var wrap = el("div", "confirmbox");
    var label = el("label");
    var box = el("input");
    box.type = "checkbox";
    box.checked = !!licence.confirmed;
    box.addEventListener("change", function () {
      api("POST", "/api/confirm", {
        kind: licence.kind,
        confirmed: box.checked,
        on: box.checked ? (asOf() || state.today) : "",
        note: ""
      }).then(function () {
        flash(box.checked
          ? licence.label + " is confirmed — the DRAFT stamp is lifted."
          : licence.label + " is back to DRAFT.", "ok");
        return reloadBoard();
      }).catch(fail);
    });
    label.appendChild(box);
    label.appendChild(document.createTextNode(
      " I have confirmed these figures with " + licence.authority +
      (licence.confirmedOn ? " (recorded " + licence.confirmedOn + ")" : "")));
    wrap.appendChild(label);
    if (status.draft) {
      wrap.appendChild(el("p", "hint", "Still to confirm: " + status.draftWhy.join("; ") + "."));
    }
    return wrap;
  }

  function checklistSheet(licence) {
    var sheet = el("div", "sheet");
    sheet.appendChild(el("h3", null, "Renewal checklist"));
    var list = el("ul", "ticks");
    licence.checklist.forEach(function (item, index) {
      var li = el("li", item.done ? "done" : null);
      var label = el("label");
      var box = el("input");
      box.type = "checkbox";
      box.checked = !!item.done;
      box.addEventListener("change", function () {
        api("PUT", "/api/checklist", { kind: licence.kind, index: index, done: box.checked })
          .then(reloadBoard).catch(fail);
      });
      label.appendChild(box);
      label.appendChild(document.createTextNode(" " + item.text));
      li.appendChild(label);
      list.appendChild(li);
    });
    sheet.appendChild(list);
    return sheet;
  }

  function renderGaps() {
    var wrap = $("gaps");
    clear(wrap);
    if (!state || state.gaps.length === 0) {
      wrap.appendChild(el("p", "empty", "Every shipped starting entry is on your register."));
      return;
    }
    var grid = el("div", "gaplist");
    state.gaps.forEach(function (preset) {
      var card = el("div", "gap");
      card.appendChild(el("h4", null, preset.label));
      card.appendChild(el("p", null, preset.appliesTo));
      var add = el("button", null, "Add it");
      add.type = "button";
      add.addEventListener("click", function () {
        api("POST", "/api/preset?kind=" + encodeURIComponent(preset.kind))
          .then(function () { flash(preset.label + " added. Now type in the dates from your own paper.", "ok"); return reload(); })
          .catch(fail);
      });
      card.appendChild(add);
      grid.appendChild(card);
    });
    wrap.appendChild(grid);
  }

  // ---------- the licence form ----------

  function fillSelect(select, items, valueOf, labelOf, blank) {
    clear(select);
    if (blank) {
      var none = el("option", null, blank);
      none.value = "";
      select.appendChild(none);
    }
    items.forEach(function (item) {
      var option = el("option", null, labelOf(item));
      option.value = valueOf(item);
      select.appendChild(option);
    });
  }

  function renderFormOptions() {
    fillSelect($("l-preset"), state.presets, function (p) { return p.kind; },
      function (p) { return p.label; }, "— type my own —");
    fillSelect($("l-authority"), state.authorities, function (a) { return a.code; },
      function (a) { return a.label; });
    fillSelect($("l-cadence"), state.cadences, function (c) { return c.code; },
      function (c) { return c.code + " — " + c.label; });

    var licenceList = state.licences;
    [["f-kind", null], ["g-kind", null], ["v-kind", "— unfiled —"]].forEach(function (pair) {
      fillSelect($(pair[0]), licenceList, function (l) { return l.kind; },
        function (l) { return l.label; }, pair[1]);
    });
    $("v-accept").textContent = "accepted: " + state.defaults.allowedExts +
      " · up to " + state.defaults.maxDocMiB + " MiB";
  }

  function loadIntoForm(licence) {
    $("l-kind").value = licence.kind || "";
    $("l-authority").value = licence.authority || "OTHER";
    $("l-cadence").value = licence.cadence || "anniversary";
    $("l-label").value = licence.label || "";
    $("l-office").value = licence.office || "";
    $("l-number").value = licence.number || "";
    $("l-issued").value = licence.issuedOn || "";
    $("l-expires").value = licence.expiresOn || "";
    $("l-validity").value = licence.validityMonths || 0;
    $("l-lead").value = licence.filingLeadDays || 0;
    $("l-fileby-month").value = licence.fileByMonth || 0;
    $("l-fileby-day").value = licence.fileByDay || 0;
    $("l-fee").value = licence.feeCentavos ? pesos(licence.feeCentavos) : "";
    $("l-citation").value = licence.citation || "";
    $("l-note").value = licence.note || "";
    $("l-suggest-note").textContent = licence.note || "";
    showTab("licence");
  }

  function currentLicence(kind) {
    var found = null;
    state.licences.forEach(function (l) { if (l.kind === kind) { found = l; } });
    return found;
  }

  function submitLicence(event) {
    event.preventDefault();
    var kind = $("l-kind").value.trim().toLowerCase();
    var existing = currentLicence(kind);
    var payload = {
      kind: kind,
      authority: $("l-authority").value,
      label: $("l-label").value.trim(),
      office: $("l-office").value.trim(),
      number: $("l-number").value.trim(),
      issuedOn: $("l-issued").value,
      expiresOn: $("l-expires").value,
      cadence: $("l-cadence").value,
      validityMonths: num("l-validity"),
      filingLeadDays: num("l-lead"),
      fileByMonth: num("l-fileby-month"),
      fileByDay: num("l-fileby-day"),
      feeCentavos: $("l-fee").value.trim(),
      note: $("l-note").value.trim(),
      citation: $("l-citation").value.trim()
    };
    if (existing) {
      // Carry the parts of the row the form does not show, so an edit cannot
      // quietly drop a lodged renewal or the operator's confirmation.
      payload.validityBasis = existing.validityBasis;
      payload.deadlineBasis = existing.deadlineBasis;
      payload.feeBasis = existing.feeBasis;
      payload.confirmed = existing.confirmed;
      payload.confirmedOn = existing.confirmedOn;
      payload.confirmedNote = existing.confirmedNote;
      payload.filing = existing.filing;
      payload.checklist = existing.checklist;
      payload.fromPreset = existing.fromPreset;
    }
    api("PUT", "/api/licence", payload).then(function (saved) {
      flash(saved.label + " saved.", "ok");
      return reload();
    }).catch(fail);
  }

  function suggestExpiry() {
    var kind = $("l-kind").value.trim().toLowerCase();
    var issued = $("l-issued").value;
    if (!kind) { flash("Give the licence a short code first.", "bad"); return; }
    api("GET", "/api/suggest-expiry?kind=" + encodeURIComponent(kind) +
      "&issuedOn=" + encodeURIComponent(issued)).then(function (payload) {
      if (payload.found) {
        $("l-expires").value = payload.suggested;
        $("l-suggest-note").textContent = payload.note ||
          "Worked out from the issue date and the cycle on this row. The date printed on your paper always wins.";
      } else {
        $("l-suggest-note").textContent = payload.note;
        flash(payload.note, "bad");
      }
    }).catch(fail);
  }

  // ---------- renewals in flight ----------

  function renderInFlight() {
    var wrap = $("inflight");
    clear(wrap);
    var any = false;
    board.rows.forEach(function (row) {
      if (!row.status.renewalFiled) { return; }
      any = true;
      var step = el("div", "step" + (row.status.lapsed ? " late" : " critical"));
      var head = el("div", "head");
      head.appendChild(el("span", "name", row.licence.label));
      head.appendChild(el("span", "order", row.licence.authority));
      step.appendChild(head);
      step.appendChild(el("p", "auth", "Lodged " + row.status.filedOn +
        (row.licence.filing && row.licence.filing.reference
          ? " under reference " + row.licence.filing.reference
          : " with no reference recorded")));
      step.appendChild(el("p", "waits", row.status.action));
      step.appendChild(el("p", "note",
        "The row still reads " + row.status.level +
        ". Lodging does not by itself extend a licence, and this tool will not say whether you may keep operating on a lodged application — ask " +
        row.licence.authority + "."));
      wrap.appendChild(step);
    });
    if (!any) {
      wrap.appendChild(el("p", "empty", "No renewal is recorded as lodged. That is only as true as what you have entered here."));
    }
  }

  // ---------- reminders ----------

  function renderReminders() {
    var wrap = $("reminder-list");
    clear(wrap);
    var contact = [];
    if (!state.holder.email) { contact.push("no email address"); }
    if (!state.holder.mobile) { contact.push("no mobile number"); }
    $("r-contact-note").textContent = contact.length
      ? "Settings has " + contact.join(" and ") + " recorded, so that channel cannot be prepared yet."
      : "Reminders will be addressed to " + state.holder.email + " and " + state.holder.mobile + ", by you.";

    if (!state.reminders || state.reminders.length === 0) {
      wrap.appendChild(el("p", "empty", "Nothing prepared yet."));
      return;
    }
    state.reminders.forEach(function (reminder) {
      var card = el("div", "sheet" + (reminder.draft ? " draft" : ""));
      card.appendChild(el("h3", null, reminder.subject));
      card.appendChild(el("p", "where2", reminder.channel + " to " + reminder.to +
        " · prepared " + reminder.preparedOn + " · " + reminder.state));
      var body = el("pre", "msg", reminder.body);
      card.appendChild(body);

      var row = el("div", "btnrow");
      var link = el("a", "btn primary", reminder.channel === "sms" ? "Open in my messages app" : "Open in my mail app");
      link.href = reminder.link;
      row.appendChild(link);

      var mark = el("button", "btn ghost", reminder.sent ? "It was not sent after all" : "I have sent it");
      mark.type = "button";
      mark.addEventListener("click", function () {
        api("PUT", "/api/reminder", {
          id: reminder.id,
          sent: !reminder.sent,
          on: asOf() || state.today
        }).then(function () { return reload(); }).catch(fail);
      });
      row.appendChild(mark);
      card.appendChild(row);
      wrap.appendChild(card);
    });
  }

  // ---------- the vault ----------

  function renderVault() {
    var wrap = $("vault-list");
    clear(wrap);
    if (!state.vault || state.vault.length === 0) {
      wrap.appendChild(el("p", "empty", "The vault is empty."));
      return;
    }
    state.vault.forEach(function (doc) {
      var card = el("div", "sheet");
      card.appendChild(el("h3", null, doc.title));
      card.appendChild(el("p", "where2",
        (doc.kind ? "filed against " + doc.kind : "unfiled") +
        " · " + doc.ext + " · " + Math.max(1, Math.round(doc.bytes / 1024)) + " KiB · added " + doc.addedOn));
      if (doc.note) { card.appendChild(el("p", "notes", doc.note)); }
      card.appendChild(el("p", "where2", "stored as " + doc.id + doc.ext + " — the filename carries nothing else"));

      var row = el("div", "btnrow");
      var open = el("a", "btn ghost", "Download it");
      open.href = "/api/vault/doc?id=" + encodeURIComponent(doc.id);
      row.appendChild(open);

      var verify = el("button", "btn ghost", "Check the file");
      verify.type = "button";
      verify.addEventListener("click", function () {
        api("GET", "/api/vault/verify?id=" + encodeURIComponent(doc.id)).then(function (payload) {
          flash(payload.note, payload.matches ? "ok" : "bad");
        }).catch(fail);
      });
      row.appendChild(verify);

      var drop = el("button", "btn ghost", "Delete it");
      drop.type = "button";
      drop.addEventListener("click", function () {
        if (!window.confirm("Delete \"" + doc.title + "\" from the vault? The file itself is removed and cannot be recovered from here.")) { return; }
        api("DELETE", "/api/vault/doc?id=" + encodeURIComponent(doc.id))
          .then(function () { flash("Deleted.", "ok"); return reload(); })
          .catch(fail);
      });
      row.appendChild(drop);
      card.appendChild(row);
      wrap.appendChild(card);
    });
  }

  function addDocument() {
    var input = $("v-file");
    if (!input.files || input.files.length === 0) {
      flash("Choose a file first.", "bad");
      return;
    }
    var file = input.files[0];
    var query = "/api/vault/doc?filename=" + encodeURIComponent(file.name) +
      "&title=" + encodeURIComponent($("v-title").value.trim()) +
      "&note=" + encodeURIComponent($("v-note").value.trim());
    if ($("v-kind").value) { query += "&kind=" + encodeURIComponent($("v-kind").value); }

    // The file's bytes are the whole request body: no form encoding, no
    // multipart, and the operator's filename never leaves this page except as
    // the extension the server keeps.
    window.fetch(query, { method: "POST", body: file }).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (payload) {
        if (!response.ok) { throw new Error(payload.error || "the vault refused that file"); }
        flash("Stored as " + payload.id + payload.ext + ".", "ok");
        input.value = "";
        $("v-title").value = "";
        $("v-note").value = "";
        return reload();
      });
    }).catch(fail);
  }

  // ---------- settings ----------

  function renderSettings() {
    $("h-name").value = state.holder.name || "";
    $("h-establishment").value = state.holder.establishment || "";
    $("h-lgu").value = state.holder.lgu || "";
    $("h-email").value = state.holder.email || "";
    $("h-mobile").value = state.holder.mobile || "";
    $("w-notice").value = state.windows.noticeDays;
    $("w-warn").value = state.windows.warnDays;
    $("w-urgent").value = state.windows.urgentDays;
    $("c-sat").checked = !!state.calendar.closedSaturday;
    $("c-sun").checked = !!state.calendar.closedSunday;
    $("c-rule").value = state.closedDayRule;
    $("data-paths").textContent =
      "register   " + state.dataFile + "\n" +
      "vault      " + state.vaultDir + "\n" +
      "deadline   " + state.defaults.lguDeadline;

    var holidays = $("holiday-list");
    clear(holidays);
    if (state.calendar.holidays.length === 0) {
      holidays.appendChild(el("p", "empty",
        "No non-working days entered. Only Saturdays and Sundays are treated as closed until you add some."));
    } else {
      state.calendar.holidays.forEach(function (holiday) {
        var row = el("div", "prereq-row");
        row.appendChild(el("span", "name2", holiday.on));
        row.appendChild(document.createTextNode(holiday.name));
        row.appendChild(el("span", "why2", holiday.source || "no source recorded — unverified"));
        var drop = el("button", null, "Remove");
        drop.type = "button";
        drop.addEventListener("click", function () {
          api("DELETE", "/api/holiday?on=" + encodeURIComponent(holiday.on))
            .then(function (payload) { state = payload; render(); return reloadBoard(); })
            .catch(fail);
        });
        row.appendChild(drop);
        holidays.appendChild(row);
      });
    }

    var buttons = $("preset-buttons");
    clear(buttons);
    var all = el("button", "btn primary", "Add every starting entry");
    all.type = "button";
    all.addEventListener("click", function () {
      api("POST", "/api/preset", undefined).then(function (payload) {
        flash(payload.added.length + " added. Delete what does not apply to you, then type in your own dates.", "ok");
        return reload();
      }).catch(fail);
    });
    buttons.appendChild(all);

    var notes = $("preset-notes");
    clear(notes);
    var details = el("details", "assumptions");
    details.appendChild(el("summary", null, "What each starting entry rests on, and where this tool stopped short"));
    state.presets.forEach(function (preset) {
      var p = el("p");
      p.appendChild(el("strong", null, preset.label + ". "));
      p.appendChild(document.createTextNode(preset.note));
      details.appendChild(p);
    });
    notes.appendChild(details);
  }

  function saveSettings() {
    api("PUT", "/api/settings", {
      holder: {
        name: $("h-name").value.trim(),
        establishment: $("h-establishment").value.trim(),
        lgu: $("h-lgu").value.trim(),
        email: $("h-email").value.trim(),
        mobile: $("h-mobile").value.trim()
      },
      windows: {
        noticeDays: num("w-notice"),
        warnDays: num("w-warn"),
        urgentDays: num("w-urgent")
      },
      calendar: {
        closedSaturday: $("c-sat").checked,
        closedSunday: $("c-sun").checked,
        holidays: state.calendar.holidays
      },
      closedDayRule: $("c-rule").value
    }).then(function (payload) {
      state = payload;
      flash("Settings saved.", "ok");
      render();
      return reloadBoard();
    }).catch(fail);
  }

  // ---------- tabs ----------

  var tabs = ["board", "licence", "renewal", "reminders", "vault", "settings"];

  function showTab(name) {
    tabs.forEach(function (tab) {
      $("panel-" + tab).hidden = tab !== name;
    });
    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-pressed", buttons[i].getAttribute("data-tab") === name ? "true" : "false");
    }
  }

  // ---------- render ----------

  function render() {
    $("data-file").textContent = state.dataFile;
    renderFormOptions();
    renderBoard();
    renderInFlight();
    renderReminders();
    renderVault();
    renderSettings();
  }

  // ---------- theme ----------

  function currentTheme() {
    var set = document.documentElement.getAttribute("data-theme");
    if (set) { return set; }
    return (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) ? "dark" : "light";
  }

  function paintThemer(button) {
    var dark = currentTheme() === "dark";
    button.textContent = dark ? "\u2600 Light" : "\u263e Dark";
    button.setAttribute("aria-label", dark ? "Switch to light theme" : "Switch to dark theme");
  }

  function wireThemer() {
    var button = document.querySelector("[data-themer]");
    if (!button) { return; }
    paintThemer(button);
    button.addEventListener("click", function () {
      var next = currentTheme() === "dark" ? "light" : "dark";
      document.documentElement.setAttribute("data-theme", next);
      try { window.localStorage.setItem("omsme-theme", next); } catch (e) { /* private browsing */ }
      paintThemer(button);
    });
  }

  // ---------- wiring ----------

  function start() {
    wireThemer();

    var buttons = document.querySelectorAll(".tabs button");
    for (var i = 0; i < buttons.length; i++) {
      (function (button) {
        button.addEventListener("click", function () { showTab(button.getAttribute("data-tab")); });
      }(buttons[i]));
    }

    $("asof").addEventListener("change", function () { reloadBoard().then(renderInFlight); });
    $("window-days").addEventListener("change", function () { $("r-days").value = $("window-days").value; });

    $("licence-form").addEventListener("submit", submitLicence);
    $("l-suggest").addEventListener("click", suggestExpiry);
    $("l-preset").addEventListener("change", function () {
      var kind = $("l-preset").value;
      if (!kind) { return; }
      state.presets.forEach(function (preset) {
        if (preset.kind !== kind) { return; }
        var existing = currentLicence(kind);
        loadIntoForm(existing || {
          kind: preset.kind,
          authority: preset.authority,
          label: preset.label,
          office: preset.office,
          cadence: preset.cadence,
          validityMonths: preset.validityMonths,
          filingLeadDays: preset.filingLeadDays,
          fileByMonth: preset.fileByMonth,
          fileByDay: preset.fileByDay,
          citation: preset.citation,
          note: preset.note
        });
        $("l-suggest-note").textContent = preset.note;
      });
    });

    $("f-save").addEventListener("click", function () {
      api("POST", "/api/filing", {
        kind: $("f-kind").value,
        filedOn: $("f-filed").value,
        reference: $("f-ref").value.trim(),
        note: $("f-note").value.trim()
      }).then(function () {
        flash("Recorded as lodged. The licence still reads exactly as its expiry date makes it.", "ok");
        return reload();
      }).catch(fail);
    });

    $("f-clear").addEventListener("click", function () {
      api("DELETE", "/api/filing?kind=" + encodeURIComponent($("f-kind").value))
        .then(function () { flash("Cleared.", "ok"); return reload(); })
        .catch(fail);
    });

    $("g-save").addEventListener("click", function () {
      api("POST", "/api/grant", {
        kind: $("g-kind").value,
        number: $("g-number").value.trim(),
        issuedOn: $("g-issued").value,
        expiresOn: $("g-expires").value,
        on: asOf() || state.today
      }).then(function (saved) {
        flash(saved.label + " now runs to " + saved.expiresOn + ". The term it replaced is in the row's history.", "ok");
        return reload();
      }).catch(fail);
    });

    $("r-prepare").addEventListener("click", function () {
      api("POST", "/api/reminders", {
        asOf: asOf(),
        days: num("r-days"),
        channel: $("r-channel").value
      }).then(function (payload) {
        flash(payload.prepared.length + " written. " + payload.note, "ok");
        return reload();
      }).catch(fail);
    });

    $("r-forget").addEventListener("click", function () {
      if (!window.confirm("Clear the log of prepared reminders?")) { return; }
      api("DELETE", "/api/reminders").then(function () { return reload(); }).catch(fail);
    });

    $("v-add").addEventListener("click", addDocument);
    $("settings-save").addEventListener("click", saveSettings);

    $("hol-add").addEventListener("click", function () {
      api("POST", "/api/holiday", {
        on: $("hol-on").value,
        name: $("hol-name").value.trim(),
        source: $("hol-source").value.trim()
      }).then(function (payload) {
        state = payload;
        $("hol-on").value = "";
        $("hol-name").value = "";
        $("hol-source").value = "";
        flash("Added. Any deadline landing on it has moved.", "ok");
        render();
        return reloadBoard();
      }).catch(fail);
    });

    reload().then(function () {
      if (state && state.today && !$("asof").value) { $("asof").value = state.today; }
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start);
  } else {
    start();
  }
}());
