#!/usr/bin/env python3
"""Extract Highway Code rules + annexes from the PDF into internal/content/rules.json.

Usage: python3 tools/extract.py assets/<highway-code>.pdf internal/content/rules.json
Requires poppler's `pdftotext`.
"""
import json, re, subprocess, sys
from collections import Counter

CHAPTERS = [
    ("H1", "H3", "Introduction: Hierarchy of road users"),
    (1, 35, "Rules for pedestrians"),
    (36, 46, "Powered wheelchairs and mobility scooters"),
    (47, 58, "Rules about animals"),
    (59, 82, "Rules for cyclists"),
    (83, 88, "Rules for motorcyclists"),
    (89, 102, "Rules for drivers and motorcyclists"),
    (103, 158, "General rules, techniques and advice"),
    (159, 203, "Using the road"),
    (204, 225, "Road users requiring extra care"),
    (226, 237, "Driving in adverse weather"),
    (238, 252, "Waiting and parking"),
    (253, 273, "Motorways"),
    (274, 287, "Breakdowns and incidents"),
    (288, 307, "Road works, level crossings and tramways"),
]
ANNEX_TITLES = [
    ("You and your bicycle", r"^1\.You and your bicycle"),
    ("Motorcycle licence requirements", r"^2\.Motorcycle licence"),
    ("Motor vehicle documentation and learner drivers", r"^3\.Motor vehicle documentation"),
    ("The road user and the law", r"^4\.The road user and the law"),
    ("Penalties", r"^Annex 5\. Penalties"),
    ("Vehicle maintenance, safety and security", r"^Vehicle maintenance,$"),
    ("First aid on the road", r"^First aid on the road"),
    ("Safety code for new drivers", r"^Safety code for new drivers"),
    ("END", r"^Further reading and conversions"),
]

NOISE = re.compile(r"^(Contents|highwaycodeuk\.co\.uk|AAATHE|\d{1,3})$")


def chapter_for(n):
    if isinstance(n, str):
        return CHAPTERS[0][2]
    for lo, hi, name in CHAPTERS[1:]:
        if lo <= n <= hi:
            return name
    return "Other"


CHAPTER_BREAKS = [
    "Rules for users of powered", "Rules about animals", "Rules for cyclists",
    "Rules for motorcyclists", "Rules for drivers and", "General rules, techniques",
    "Road users requiring extra care", "Rules for road users requiring",
    "Driving in adverse weather", "Waiting and parking", "Breakdowns and incidents",
    "Road works, level crossings", "Rules for road works", "Rules for motorways",
]


def is_heading(body, i):
    """A numbered line is a sub-section heading if it is followed (soon) by a rule
    line or by unnumbered prose that belongs to an inserted annex block."""
    l = body[i].strip()
    if re.match(r"^\d+\.\s?\d", l):      # "7.5 tonnes ..." is a list item, not a heading
        return False
    for j in range(i + 1, min(i + 4, len(body))):
        t = body[j].strip()
        if not t:
            continue
        return bool(re.match(r"^\d{1,3}\.\s?\S", t) or t[0].isupper())
    return False


def clean_lines(text):
    out = []
    for ln in text.replace("​", "").replace(" ", " ").splitlines():
        s = ln.rstrip()
        if NOISE.match(s.strip()):
            continue
        out.append(s)
    return out


def fix_spacing(s, vocab):
    # The PDF drops spaces around bold text. Repair the common cases.
    s = re.sub(r"(MUST NOT|MUST|DO NOT|NOT)(?=[a-z])", r"\1 ", s)
    s = re.sub(r"MUSTNOT", "MUST NOT", s)
    s = re.sub(r"(?<=[a-z])(MUST|DO NOT|DO)\b", r" \1", s)
    s = re.sub(r"(?<=[a-z])(?=[A-Z][a-z])", " ", s)          # seeRule -> see Rule
    s = re.sub(r"(?<=[a-z,])\(", " (", s)
    s = re.sub(r",(?=[A-Za-z])", ", ", s)                     # footways(including
    s = re.sub(r"(?<=[a-z])\.(?=[A-Z][a-z])", ". ", s)        # guidance.Raised
    s = re.sub(r"(?<=Rule)(?=\d)", " ", s)
    s = re.sub(r"(?<=\d)(?=(?!st\b|nd\b|rd\b|th\b|mph\b|cc\b|kW\b|mm\b|cm\b|kg\b|km)[a-z]{2,})", " ", s)                     # Rule253
    s = re.sub(r"(?<=[a-z])(?=\d{2,})", " ", s)

    def split_word(m):
        w = m.group(0)
        lw = w.lower()
        if vocab[lw] > 2 or len(w) < 6:
            return w
        best = None
        for i in range(2, len(w) - 1):
            a, b = lw[:i], lw[i:]
            if vocab[a] >= 3 and vocab[b] >= 3 and len(a) >= 2 and len(b) >= 2:
                score = min(vocab[a], vocab[b])
                if a in ("a", "i") or len(a) >= 2:
                    if best is None or score > best[0]:
                        best = (score, i)
        if best:
            return w[: best[1]] + " " + w[best[1]:]
        return w

    s = re.sub(r"[A-Za-z]+", split_word, s)
    s = re.sub(r"[ \t]+", " ", s)
    return s


def join(lines):
    text = "\n".join(lines)
    # Re-flow: keep bullets/sub-items on their own lines, join wrapped lines.
    paras, cur = [], ""
    for ln in text.splitlines():
        t = ln.strip()
        if not t:
            if cur:
                paras.append(cur)
                cur = ""
            continue
        if t.startswith("●") or re.match(r"^[A-E]\. ", t) or re.match(r"^Laws? ", t):
            if cur:
                paras.append(cur)
            cur = t.replace("● ", "• ").replace("●", "•")
        else:
            cur = (cur + " " + t) if cur else t
    if cur:
        paras.append(cur)
    # drop unnumbered sub-headings ("Dual carriageways", "Documentation"):
    # short, no punctuation, followed by a new sentence or nothing at all
    kept = []
    for i, p in enumerate(paras):
        nxt = paras[i + 1] if i + 1 < len(paras) else None
        heading = (len(p) < 60 and p[0].isupper() and not re.search(r"[.:;!?)’'0-9]$", p)
                   and not p.startswith(("•", "Law")) and not re.search(r"\b(MUST|should|you|You)\b", p))
        if heading and (nxt is None or nxt[0].isupper()):
            continue
        kept.append(p)
    paras = kept
    merged = []
    for p in paras:
        if merged and (p[0].islower() or not re.search(r"[.:;!?)’']$", merged[-1])) and not p.startswith(("•", "Law")):
            merged[-1] += " " + p
        else:
            merged.append(p)
    return "\n".join(merged)


def main(pdf, out):
    raw = subprocess.run(["pdftotext", pdf, "-"], capture_output=True, text=True, check=True).stdout
    lines = clean_lines(raw)
    vocab = Counter(w.lower() for w in re.findall(r"[A-Za-z]+", " ".join(lines)))

    # --- rules ---
    start = next(i for i, l in enumerate(lines) if l.startswith("Hierarchy of Road Users"))
    annex_start = next(i for i, l in enumerate(lines) if l.strip() == "Annexes" and i > start)
    body = lines[start:annex_start]

    rules, cur, sub = [], None, ""
    expected_h = 1
    last = 0
    i = 0
    while i < len(body):
        l = body[i].strip()
        mh = re.match(r"^Rule H(\d)(?: - .*)?$", l)
        mr = re.match(r"^(\d{1,3})\.\s?(.*)$", l)
        if mh and int(mh.group(1)) == expected_h:
            cur = {"id": "H" + mh.group(1), "chapter": chapter_for("H"), "section": "", "lines": []}
            # the heading "Rule H2 - Rule for drivers, ... horse" wraps onto the next line
            if " - " in l and i + 1 < len(body) and body[i + 1][:1].islower():
                i += 1
            rules.append(cur)
            expected_h += 1
        elif mr and int(mr.group(1)) <= 12 and len(l) < 60 and not l.endswith(".") and is_heading(body, i):
            # numbered sub-section heading ("2.Crossing the road"); anything
            # between it and the next rule (e.g. duplicated annex text) is dropped.
            sub = mr.group(2).strip()
            cur = None
        elif mr and last < 307 and int(mr.group(1)) in (last + 1, last + 2):
            n = int(mr.group(1))
            cur = {"id": str(n), "chapter": chapter_for(n), "section": sub, "lines": [mr.group(2)]}
            rules.append(cur)
            last = n
        elif any(l.startswith(h) for h in CHAPTER_BREAKS):
            cur = None
            sub = ""
        elif l.startswith(("Download", "Read The Highway Code")):
            pass
        elif cur is not None:
            cur["lines"].append(body[i])
        i += 1

    # Drop chapter intro blurbs that leaked into the previous rule: chapter titles from contents
    out_rules = []
    for r in rules:
        text = fix_spacing(join(r["lines"]), vocab)
        text = re.sub(r"\n\d{1,2}\.[A-Z][^\n]{0,60}$", "", text.strip())
        # first sentence fragment before '.' is usually the bold title
        title = ""
        m = re.match(r"^([A-Z][^.\n]{2,60})\.\s", text)
        if m and r["id"][0] != "H":
            title = m.group(1)
        out_rules.append({"id": r["id"], "chapter": r["chapter"], "section": r["section"],
                          "title": title, "text": text.strip()})

    # --- annexes ---
    alines = lines[annex_start:]
    idx = []
    for title, pat in ANNEX_TITLES:
        for j, l in enumerate(alines):
            if re.match(pat, l.strip()):
                idx.append((title, j))
                break
    annexes = []
    for k in range(len(idx) - 1):
        title, a = idx[k]
        _, b = idx[k + 1]
        text = fix_spacing(join(alines[a + 1:b]), vocab)
        annexes.append({"id": "A%d" % (k + 1), "chapter": "Annexes", "section": "",
                        "title": "Annex %d: %s" % (k + 1, title), "text": text.strip()})

    with open(out, "w") as f:
        json.dump({"rules": out_rules + annexes}, f, indent=1, ensure_ascii=False)
    print("rules:", len(out_rules), "annexes:", len(annexes))
    ids = [r["id"] for r in out_rules if r["id"][0] != "H"]
    missing = sorted(set(range(1, 308)) - {int(x) for x in ids})
    print("missing:", missing)


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
