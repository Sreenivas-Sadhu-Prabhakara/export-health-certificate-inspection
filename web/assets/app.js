/* Export health certificate organiser - the local interface.
 * Every rule is in the Go package behind /api; this file draws its answers and
 * works nothing out itself. Everything typed by the owner goes into the page as
 * text (textContent), never as markup. */
(function () {
  "use strict";

  function $(id) { return document.getElementById(id); }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = String(text);
    return n;
  }
  function clear(n) { while (n.firstChild) n.removeChild(n.firstChild); }
  function val(id) { return $(id).value.trim(); }

  function flash(message, level, extra) {
    var box = $("flash");
    clear(box);
    box.appendChild(document.createTextNode(message));
    if (extra && extra.length) {
      var ul = el("ul");
      extra.forEach(function (x) { ul.appendChild(el("li", "", x)); });
      box.appendChild(ul);
    }
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
    if (message) box.scrollIntoView({ block: "nearest" });
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function api(method, path, body) {
    var opts = { method: method, headers: {} };
    if (body !== undefined) { opts.headers["Content-Type"] = "application/json"; opts.body = JSON.stringify(body); }
    return fetch(path, opts).then(function (res) {
      var type = res.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!res.ok) throw new Error("the tool returned " + res.status);
        return res.text();
      }
      return res.json().then(function (p) {
        if (!res.ok) throw new Error((p && p.error) || ("the tool returned " + res.status));
        return p;
      });
    });
  }

  function dl(pairs) {
    var d = el("dl");
    pairs.forEach(function (p) {
      if (p[1] === undefined || p[1] === null || p[1] === "") return;
      d.appendChild(el("dt", "", p[0]));
      d.appendChild(el("dd", "", p[1]));
    });
    return d;
  }
  function chip(level, text) { return el("span", "chip " + level, text); }
  function button(text, fn) { var b = el("button", "", text); b.type = "button"; b.addEventListener("click", fn); return b; }
  function option(value, label) { var o = el("option", "", label); o.value = value; return o; }
  function kg(grams) {
    if (!grams) return "";
    var whole = Math.floor(grams / 1000), frac = String(grams % 1000);
    while (frac.length < 3) frac = "0" + frac;
    return whole.toLocaleString("en-US") + "." + frac + " kg";
  }
  function kgInput(grams) {
    if (!grams) return "";
    var frac = String(grams % 1000); while (frac.length < 3) frac = "0" + frac;
    return Math.floor(grams / 1000) + "." + frac;
  }

  /* ---------- state ---------- */
  var S = null, openId = null, lastVerdict = null;

  function load() {
    return api("GET", "api/state").then(function (s) {
      S = s;
      $("data-file").textContent = s.dataFile;
      $("data-path").textContent = s.dataFile;
      $("lead-text").textContent = s.settings.applicationLeadDays;
      drawConsignments(); drawApprovals(); drawRequirements(); drawCertificates(); drawSettings(); fillSelects();
      if (openId) openConsignment(openId);
    }).catch(fail);
  }

  function authLabel(code) {
    for (var i = 0; i < S.authorities.length; i++) if (S.authorities[i].code === code) return S.authorities[i].label;
    return code;
  }
  function estName(id) {
    for (var i = 0; i < S.establishments.length; i++) if (S.establishments[i].id === id) return S.establishments[i].name + " (" + S.establishments[i].approvalNo + ")";
    return "not on the register";
  }
  function consignment(id) {
    for (var i = 0; i < S.consignments.length; i++) if (S.consignments[i].id === id) return S.consignments[i];
    return null;
  }

  /* ---------- tabs ---------- */
  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) { b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false"); });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }
  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { flash(""); showTab(b.getAttribute("data-tab")); });
  });

  /* ---------- consignments ---------- */
  function drawConsignments() {
    var box = $("consignment-list"); clear(box);
    $("consignment-empty").hidden = S.consignments.length > 0;
    var un = $("unshipped"); clear(un);
    if (S.unshipped.length) {
      var r = el("div", "rec bad");
      r.appendChild(el("div", "name", "Shipment date reached with no certificate recorded"));
      var ul = el("ul");
      S.unshipped.forEach(function (u) { ul.appendChild(el("li", "", u.ref + " - " + u.destination + ", shipment " + u.shipmentDate + (u.daysPast ? " (" + u.daysPast + " days ago)" : " (today)"))); });
      r.appendChild(ul);
      r.appendChild(el("p", "", "Either the certificate is not entered here, or the consignment shipped without one. Record it under Issued certificates."));
      un.appendChild(r);
    }
    var list = S.consignments.slice().sort(function (a, b) { return (a.shipmentDate || "9") < (b.shipmentDate || "9") ? -1 : 1; });
    list.forEach(function (c) {
      var r = el("div", "rec " + (c.ready ? "ok" : "bad"));
      var top = el("div", "top");
      top.appendChild(el("span", "name", c.ref));
      top.appendChild(c.ready ? chip("ok", "ready to apply") : chip("bad", "DRAFT - " + c.blocks + " blocking"));
      r.appendChild(top);
      r.appendChild(dl([["Destination", c.destination + (c.destCountry ? " / " + c.destCountry : "")], ["Category", c.category],
        ["Shipment", c.shipmentDate || "not recorded"], ["From", estName(c.establishmentId)], ["Net weight", kg(c.netGrams)]]));
      var acts = el("div", "acts");
      acts.appendChild(button("Open", function () { openConsignment(c.id); $("detail").scrollIntoView(); }));
      acts.appendChild(button("Edit", function () { editConsignment(c); }));
      r.appendChild(acts);
      box.appendChild(r);
    });
  }

  function openConsignment(id) {
    var c = consignment(id);
    if (!c) { openId = null; $("detail").hidden = true; return; }
    openId = id;
    api("GET", "api/verdict?id=" + encodeURIComponent(id)).then(function (v) {
      lastVerdict = v;
      $("detail").hidden = false;
      $("detail-title").textContent = "Consignment " + c.ref;
      drawVerdict(v); drawSchedule(v); drawResults(c, v);
      $("app-download").href = "api/application?download=1&id=" + encodeURIComponent(id);
      return api("GET", "api/application?id=" + encodeURIComponent(id));
    }).then(function (text) { $("app-text").textContent = text; }).catch(fail);
  }

  function drawVerdict(v) {
    var box = $("verdict"); clear(box);
    var d = el("div", "verdict " + (v.ready ? "ok" : "bad"));
    d.appendChild(el("div", "head", v.ready ? "Nothing you recorded stops this application." : "DRAFT - not ready to file."));
    d.appendChild(el("p", "hint", v.ready
      ? "That is a check of what is in this book, not a finding that the consignment complies. The authority decides."
      : "Each item below names what blocks it and where the rule comes from."));
    var ul = el("ul");
    v.findings.forEach(function (f) {
      var li = el("li");
      li.appendChild(el("span", "lvl " + f.level, f.level === "block" ? "BLOCKS" : "NOTE"));
      li.appendChild(document.createTextNode(f.text));
      var rule = f.rule && S.rules[f.rule];
      if (rule && rule.source && rule.source.title) {
        li.appendChild(el("span", "src", "Rule: " + rule.text + " - " + rule.source.title + (rule.where ? ", " + rule.where : "") + (rule.check ? " (check current rules)" : "")));
      } else if (rule) {
        li.appendChild(el("span", "src", rule.text));
      }
      ul.appendChild(li);
    });
    if (!v.findings.length) ul.appendChild(el("li", "", "No findings."));
    d.appendChild(ul);
    box.appendChild(d);
  }

  function drawSchedule(v) {
    var box = $("schedule"); clear(box);
    if (!v.requirement) { box.appendChild(el("p", "empty", "No requirement recorded for this destination and category, so the tests are unknown to this tool.")); return; }
    if (!v.tests.length) box.appendChild(el("p", "empty", "The requirement lists no tests."));
    v.tests.forEach(function (p) {
      var r = el("div", "rec " + (p.state === "ok" ? "ok" : "bad"));
      var top = el("div", "top");
      top.appendChild(el("span", "name", p.test));
      top.appendChild(chip(p.state === "ok" ? "ok" : "bad", p.state));
      r.appendChild(top);
      r.appendChild(dl([["Earliest draw", p.earliestDraw || "no age limit recorded"], ["Latest draw", p.latestDraw || (p.turnaroundSet ? "needs a shipment date" : "lab turnaround not recorded")]]));
      r.appendChild(el("p", "", p.text));
      box.appendChild(r);
    });
  }

  function drawResults(c, v) {
    var t = $("r-test"); clear(t);
    t.appendChild(option("", "Choose the test"));
    (v.requirement ? v.requirement.tests : []).forEach(function (x) { t.appendChild(option(x.name, x.name)); });
    var sup = $("r-supersedes"); clear(sup);
    sup.appendChild(option("", "Nothing - a new result"));
    var replaced = {};
    c.results.forEach(function (r) { if (r.supersedes) replaced[r.supersedes] = r.id; });
    var box = $("results"); clear(box);
    c.results.slice().reverse().forEach(function (r) {
      if (!replaced[r.id]) sup.appendChild(option(r.id, r.id + " - " + r.test + ", " + r.outcome + ", sampled " + r.sampledOn));
      var rec = el("div", "rec " + (replaced[r.id] ? "gone" : r.outcome === "pass" ? "ok" : "bad"));
      var top = el("div", "top");
      top.appendChild(el("span", "name", r.id + " · " + r.test));
      top.appendChild(replaced[r.id] ? chip("warn", "replaced by " + replaced[r.id]) : chip(r.outcome === "pass" ? "ok" : "bad", r.outcome));
      rec.appendChild(top);
      rec.appendChild(dl([["Sampled", r.sampledOn], ["Report", (r.reportNo || "") + (r.reportOn ? " of " + r.reportOn : "")], ["Lab", r.lab + (r.labOk ? " (accepted)" : " (not marked accepted)")],
        ["Report quotes", r.reportRef], ["Corrects", r.supersedes], ["Reason", r.reason], ["Recorded at", r.recordedAt]]));
      box.appendChild(rec);
    });
  }

  $("result-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    if (!openId) return;
    api("POST", "api/result", { consignmentId: openId, test: $("r-test").value, outcome: $("r-outcome").value, sampledOn: val("r-sampled"), reportOn: val("r-report"),
      lab: val("r-lab"), labOk: $("r-labok").checked, reportNo: val("r-reportno"), reportRef: val("r-ref"), supersedes: $("r-supersedes").value, reason: val("r-reason") })
      .then(function (r) {
        $("result-form").reset();
        flash("Result " + r.id + " recorded.", "ok");
        return load();
      }).catch(fail);
  });

  $("app-print").addEventListener("click", function () {
    document.body.classList.add("print-app");
    window.print();
    document.body.classList.remove("print-app");
  });

  /* ---------- consignment form ---------- */
  var editingC = null;
  function editConsignment(c) {
    editingC = c ? c.id : null;
    var x = c || { screen: {} };
    $("c-heading").textContent = c ? "Edit consignment " + c.ref : "Add a consignment";
    $("c-ref").value = x.ref || ""; $("c-est").value = x.establishmentId || "";
    $("c-dest").value = x.destination || ""; $("c-destcountry").value = x.destCountry || "";
    $("c-cat").value = x.category || ""; $("c-product").value = x.product || "";
    $("c-species").value = x.species || ""; $("c-lots").value = x.lots || "";
    $("c-net").value = kgInput(x.netGrams); $("c-pkgs").value = x.packages ? String(x.packages) : "";
    $("c-invoice").value = x.invoiceNo || ""; $("c-ship").value = x.shipmentDate || "";
    $("c-consignee").value = x.consignee || ""; $("c-port").value = x.portOfLoading || "";
    $("c-transport").value = x.transport || ""; $("c-sb").value = x.shippingBill || "";
    var sc = x.screen || {};
    $("c-coral").value = sc.coral || ""; $("c-cites").value = sc.citesI || "";
    $("c-size").value = sc.sizeMM ? String(sc.sizeMM) : ""; $("c-inside").checked = !!sc.sizeInside; $("c-clear").value = sc.clearanceRef || "";
    $("c-delete").hidden = !c;
    showTab("consignment");
  }
  $("c-new").addEventListener("click", function () { editConsignment(null); });
  $("c-delete").addEventListener("click", function () {
    if (!editingC || !window.confirm("Delete this consignment? Only one with no results or certificates can be deleted.")) return;
    api("DELETE", "api/consignment?id=" + encodeURIComponent(editingC)).then(function () {
      if (openId === editingC) openId = null;
      editConsignment(null); flash("Consignment deleted.", "ok"); return load();
    }).catch(fail);
  });
  $("consignment-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var size = val("c-size");
    if (size && !/^\d+$/.test(size)) { flash("The shell size " + JSON.stringify(size) + " must be a whole number of millimetres.", "bad"); return; }
    api("PUT", "api/consignment", {
      id: editingC || "", ref: val("c-ref"), establishmentId: $("c-est").value, destination: val("c-dest"), destCountry: val("c-destcountry"),
      category: val("c-cat"), product: val("c-product"), species: val("c-species"), lots: val("c-lots"), netKg: val("c-net"), packagesText: val("c-pkgs"),
      invoiceNo: val("c-invoice"), shipmentDate: val("c-ship"), consignee: val("c-consignee"), portOfLoading: val("c-port"), transport: val("c-transport"),
      shippingBill: val("c-sb"), results: [],
      screen: { coral: $("c-coral").value, citesI: $("c-cites").value, sizeMM: size ? parseInt(size, 10) : 0, sizeInside: $("c-inside").checked, clearanceRef: val("c-clear") }
    }).then(function (out) {
      editingC = out.consignment.id; openId = out.consignment.id;
      $("c-delete").hidden = false;
      flash("Consignment " + out.consignment.ref + " saved." + (out.warnings.length ? " Check these:" : ""), out.warnings.length ? "bad" : "ok", out.warnings);
      return load().then(function () { if (!out.warnings.length) showTab("consignments"); });
    }).catch(fail);
  });

  /* ---------- approvals ---------- */
  var editingE = null;
  var statusText = { expired: ["bad", "expired"], unknown: ["bad", "no expiry recorded"], renew: ["warn", "renew now"], notyet: ["warn", "not yet valid"], ok: ["ok", "valid today"] };
  function drawApprovals() {
    var box = $("approval-list"); clear(box);
    $("approval-empty").hidden = S.approvals.length > 0;
    S.approvals.forEach(function (row) {
      var e = row.establishment, st = statusText[row.status];
      var r = el("div", "rec " + st[0]);
      var top = el("div", "top");
      top.appendChild(el("span", "name", e.name));
      top.appendChild(chip(st[0], st[1]));
      r.appendChild(top);
      r.appendChild(dl([["Approval no.", e.approvalNo], ["Authority", authLabel(e.authority)], ["Valid", (e.validFrom || "?") + " to " + (e.validTo || "not recorded")],
        ["Markets", e.markets.join(", ") || "none recorded"], ["Categories", e.categories.join(", ") || "not recorded"], ["Note", e.note]]));
      r.appendChild(el("p", "", row.text));
      var acts = el("div", "acts");
      acts.appendChild(button("Edit", function () { editEst(e); }));
      acts.appendChild(button("Delete", function () {
        if (!window.confirm("Delete " + e.name + "?")) return;
        api("DELETE", "api/establishment?id=" + encodeURIComponent(e.id)).then(function () { flash("Establishment deleted.", "ok"); return load(); }).catch(fail);
      }));
      r.appendChild(acts);
      box.appendChild(r);
    });
  }
  function editEst(e) {
    editingE = e ? e.id : null;
    var x = e || {};
    $("e-heading").textContent = e ? "Edit " + e.name : "Add an establishment";
    $("e-name").value = x.name || ""; $("e-no").value = x.approvalNo || "";
    $("e-country").value = x.country || "IN"; fillAuthorities(); $("e-auth").value = x.authority || "";
    $("e-markets").value = (x.markets || []).join(", "); $("e-cats").value = (x.categories || []).join(", ");
    $("e-from").value = x.validFrom || ""; $("e-to").value = x.validTo || ""; $("e-note").value = x.note || "";
    if (e) $("e-name").focus();
  }
  function splitList(s) { return s.split(",").map(function (x) { return x.trim(); }).filter(Boolean); }
  $("e-new").addEventListener("click", function () { editEst(null); });
  $("e-country").addEventListener("change", fillAuthorities);
  $("est-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("PUT", "api/establishment", { id: editingE || "", name: val("e-name"), approvalNo: val("e-no"), country: $("e-country").value, authority: $("e-auth").value,
      markets: splitList(val("e-markets")), categories: splitList(val("e-cats")), validFrom: val("e-from"), validTo: val("e-to"), note: val("e-note") })
      .then(function (e) { editEst(null); flash("Establishment " + e.name + " saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- requirements ---------- */
  var editingQ = null;
  function drawRequirements() {
    var box = $("req-list"); clear(box);
    $("req-empty").hidden = S.requirements.length > 0;
    S.requirements.forEach(function (q) {
      var r = el("div", "rec " + (q.confirmed ? "ok" : "warn"));
      var top = el("div", "top");
      top.appendChild(el("span", "name", q.destination + " / " + q.category));
      top.appendChild(q.confirmed ? chip("ok", "confirmed " + q.checkedOn) : chip("warn", "unconfirmed - applications stay DRAFT"));
      r.appendChild(top);
      var ul = el("ul");
      q.tests.forEach(function (t) {
        ul.appendChild(el("li", "", t.name + " - sample age limit: " + (t.maxAgeDays === null ? "not recorded" : t.maxAgeDays + " days") +
          "; lab turnaround: " + (t.turnaroundDays === null ? "not recorded" : t.turnaroundDays + " days")));
      });
      if (!q.tests.length) ul.appendChild(el("li", "", "No tests listed."));
      r.appendChild(ul);
      r.appendChild(dl([["Source", q.source || "not recorded"]]));
      var acts = el("div", "acts");
      acts.appendChild(button("Edit", function () { editReq(q); }));
      acts.appendChild(button("Delete", function () {
        if (!window.confirm("Delete the requirement " + q.destination + " / " + q.category + "?")) return;
        api("DELETE", "api/requirement?id=" + encodeURIComponent(q.id)).then(function () { flash("Requirement deleted.", "ok"); return load(); }).catch(fail);
      }));
      r.appendChild(acts);
      box.appendChild(r);
    });
    var p = $("presets"); clear(p);
    S.presets.forEach(function (x) {
      var b = button("Add " + x.destination + " / " + x.category, function () {
        api("POST", "api/preset", { key: x.key }).then(function () { flash("Added, unconfirmed. Set the lab turnaround and check it against the current text.", "ok"); return load(); }).catch(fail);
      });
      b.className = "btn ghost";
      p.appendChild(b);
    });
  }
  var testSeq = 0;
  function testRow(t) {
    var n = ++testSeq, row = el("div", "testrow");
    function f(label, id, value, num) {
      var d = el("div", "field"), l = el("label", "", label), i = el("input");
      l.htmlFor = id; i.id = id; i.type = num ? "number" : "text"; if (num) { i.min = "0"; i.max = "3650"; }
      i.value = value === null || value === undefined ? "" : String(value);
      d.appendChild(l); d.appendChild(i); return d;
    }
    row.appendChild(f("Test", "qt-name-" + n, t.name));
    row.appendChild(f("Sample age limit, days", "qt-age-" + n, t.maxAgeDays, true));
    row.appendChild(f("Lab turnaround, days", "qt-turn-" + n, t.turnaroundDays, true));
    var rm = button("Remove", function () { row.remove(); }); rm.className = "small-btn";
    row.appendChild(rm);
    $("q-tests").appendChild(row);
  }
  function editReq(q) {
    editingQ = q ? q.id : null;
    var x = q || { tests: [] };
    $("q-heading").textContent = q ? "Edit " + q.destination + " / " + q.category : "Add a requirement";
    $("q-dest").value = x.destination || ""; $("q-cat").value = x.category || "";
    clear($("q-tests"));
    (x.tests.length ? x.tests : [{ name: "" }]).forEach(testRow);
    $("q-source").value = x.source || ""; $("q-checked").value = x.checkedOn || ""; $("q-confirmed").checked = !!x.confirmed;
    if (q) $("q-dest").focus();
  }
  $("q-addtest").addEventListener("click", function () { testRow({ name: "" }); });
  $("q-new").addEventListener("click", function () { editReq(null); });
  $("req-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var tests = [], bad = null;
    $("q-tests").querySelectorAll(".testrow").forEach(function (row) {
      var ins = row.querySelectorAll("input");
      function days(i) { var s = ins[i].value.trim(); if (!s) return null; if (!/^\d+$/.test(s)) bad = s; return parseInt(s, 10); }
      tests.push({ name: ins[0].value.trim(), maxAgeDays: days(1), turnaroundDays: days(2) });
    });
    if (bad !== null) { flash("Days must be whole numbers: " + JSON.stringify(bad), "bad"); return; }
    api("PUT", "api/requirement", { id: editingQ || "", destination: val("q-dest"), category: val("q-cat"), tests: tests, source: val("q-source"), checkedOn: val("q-checked"), confirmed: $("q-confirmed").checked })
      .then(function () { editReq(null); flash("Requirement saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- certificates ---------- */
  function drawCertificates() {
    var box = $("cert-list"); clear(box);
    $("cert-empty").hidden = S.certificates.length > 0;
    var replacedBy = {};
    S.certificates.forEach(function (c) { if (c.supersedes) replacedBy[c.supersedes] = c.id; });
    S.certificates.slice().reverse().forEach(function (c) {
      var level = !c.current ? "gone" : c.problems.length ? "bad" : "ok";
      var r = el("div", "rec " + level);
      var top = el("div", "top");
      top.appendChild(el("span", "name", "#" + c.seq + " · " + c.certNo));
      top.appendChild(!c.current ? chip("warn", "replaced by " + replacedBy[c.id]) : c.problems.length ? chip("bad", c.problems.length + " to check") : chip("ok", "current"));
      r.appendChild(top);
      r.appendChild(dl([["Consignment", c.snapshot.consignmentRef], ["Issued by", authLabel(c.authority)], ["Issued on", c.issuedOn],
        [c.docKind === "shipping-bill" ? "Shipping bill" : "Export declaration", c.docNo || "not recorded"], ["Net weight", kg(c.netGrams)], ["Packages", c.packages],
        ["Checked against", c.snapshot.establishment + ", approval " + c.snapshot.approvalNo + " to " + (c.snapshot.approvalTo || "?") + ", shipment " + (c.snapshot.shipmentDate || "?")],
        ["Corrects", c.supersedes], ["Reason", c.reason], ["Recorded at", c.recordedAt]]));
      if (c.problems.length) { var ul = el("ul"); c.problems.forEach(function (p) { ul.appendChild(el("li", "", p)); }); r.appendChild(ul); }
      box.appendChild(r);
    });
    var sup = $("h-supersedes"); clear(sup);
    sup.appendChild(option("", "Nothing - a new certificate"));
    S.certificates.forEach(function (c) { if (c.current) sup.appendChild(option(c.id, "#" + c.seq + " " + c.certNo)); });
  }
  $("cert-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    api("POST", "api/certificate", { consignmentId: $("h-con").value, certNo: val("h-no"), authority: $("h-auth").value, issuedOn: val("h-date"), docKind: $("h-kind").value,
      docNo: val("h-doc"), netKg: val("h-net"), packagesText: val("h-pkgs"), supersedes: $("h-supersedes").value, reason: val("h-reason") })
      .then(function (out) {
        $("cert-form").reset();
        flash("Certificate " + out.certificate.certNo + " recorded." + (out.problems.length ? " Check these:" : ""), out.problems.length ? "bad" : "ok", out.problems);
        return load();
      }).catch(fail);
  });
  $("h-con").addEventListener("change", function () {
    var c = consignment($("h-con").value);
    if (!c) return;
    $("h-kind").value = c.country === "PH" ? "export-declaration" : "shipping-bill";
    if (!val("h-doc")) $("h-doc").value = c.shippingBill || "";
  });
  function lookup() {
    var q = val("lookup"), out = $("lookup-out"); clear(out);
    if (!q) return;
    api("GET", "api/lookup?doc=" + encodeURIComponent(q)).then(function (l) {
      var r = el("div", "rec " + (l.matches.length === 1 ? "ok" : "bad"));
      r.appendChild(el("div", "name", l.message));
      var ul = el("ul");
      l.matches.forEach(function (c) { ul.appendChild(el("li", "", c.certNo + " - " + c.snapshot.consignmentRef + ", issued " + c.issuedOn + ", " + kg(c.netGrams))); });
      l.replaced.forEach(function (c) { ul.appendChild(el("li", "", "Replaced entry: " + c.certNo + " (#" + c.seq + ")")); });
      l.lookAlikes.forEach(function (c) { ul.appendChild(el("li", "", "Look-alike, same digits: " + c.docNo + " on " + c.certNo + " - is this the one you meant?")); });
      if (ul.firstChild) r.appendChild(ul);
      out.appendChild(r);
    }).catch(fail);
  }
  $("lookup-go").addEventListener("click", lookup);
  $("lookup").addEventListener("keydown", function (e) { if (e.key === "Enter") { e.preventDefault(); lookup(); } });

  /* ---------- settings ---------- */
  function drawSettings() {
    $("s-renew").value = S.settings.renewalLeadDays; $("s-lead").value = S.settings.applicationLeadDays;
    $("s-renew-hint").textContent = "EIC 2012: apply at least " + S.defaults.renewalLeadDays + " days before expiry";
    $("s-lead-hint").textContent = "this tool's convention, default " + S.defaults.applicationLeadDays + " - set your office's figure";
    var box = $("rules"); clear(box);
    Object.keys(S.rules).sort().forEach(function (k) {
      var x = S.rules[k], r = el("div", "rec" + (x.check ? " warn" : ""));
      r.appendChild(el("div", "name", x.text));
      if (x.source && x.source.title) {
        var p = el("p", "");
        p.appendChild(document.createTextNode(x.source.title + (x.where ? ", " + x.where : "") + " - read " + x.source.read + (x.check ? " - check current rules. " : ". ")));
        var a = el("a", "", x.source.url); a.href = x.source.url; a.rel = "noreferrer";
        p.appendChild(a);
        r.appendChild(p);
      }
      box.appendChild(r);
    });
  }
  $("settings-form").addEventListener("submit", function (ev) {
    ev.preventDefault();
    var a = val("s-renew"), b = val("s-lead");
    if (!/^\d+$/.test(a) || !/^\d+$/.test(b)) { flash("Days must be whole numbers.", "bad"); return; }
    api("PUT", "api/settings", { renewalLeadDays: parseInt(a, 10), applicationLeadDays: parseInt(b, 10) }).then(function () { flash("Settings saved.", "ok"); return load(); }).catch(fail);
  });

  /* ---------- selects ---------- */
  function fillAuthorities() {
    var keep = $("e-auth").value, country = $("e-country").value, s = $("e-auth"); clear(s);
    s.appendChild(option("", "Choose the authority"));
    S.authorities.forEach(function (a) { if (!a.country || a.country === country) s.appendChild(option(a.code, a.label)); });
    s.value = keep;
  }
  function fillSelects() {
    var keep = $("c-est").value, s = $("c-est"); clear(s);
    s.appendChild(option("", "Choose the establishment"));
    S.establishments.forEach(function (e) { s.appendChild(option(e.id, e.name + " - " + e.approvalNo)); });
    s.value = keep;
    keep = $("h-con").value; s = $("h-con"); clear(s);
    s.appendChild(option("", "Choose the consignment"));
    S.consignments.forEach(function (c) { s.appendChild(option(c.id, c.ref + " - " + c.destination + ", " + (c.shipmentDate || "no date"))); });
    s.value = keep;
    keep = $("h-auth").value; s = $("h-auth"); clear(s);
    s.appendChild(option("", "Choose the authority"));
    S.authorities.forEach(function (a) { s.appendChild(option(a.code, a.label)); });
    s.value = keep;
    var cats = $("cat-list"); clear(cats);
    S.requirements.forEach(function (q) { cats.appendChild(option(q.category, q.destination + " / " + q.category)); });
    fillAuthorities();
  }

  load().then(function () { editReq(null); });
})();
