#!/usr/bin/env python3
"""Extract Highway Code rules + annexes from the PDF into internal/content/rules.json.

Usage: python3 tools/extract.py <highway-code>.pdf internal/content/rules.json
Requires poppler's `pdftotext`.

The PDF is a browser print of a Google Doc, so plain text extraction loses
word spacing around bold text and links, paragraph breaks and table layout.
We therefore read word bounding boxes (`pdftotext -bbox-layout`) and rebuild
the text from geometry:

  * font height tells headings (>= 20), body text (~14-16) and tables (~12) apart;
  * the vertical gap between lines tells a wrapped line from a new paragraph;
  * zero-width spaces mark the boundaries of bold/link runs, where the PDF
    often has no real space;
  * table cells are assigned to columns by their x position.
"""
import html
import json
import re
import subprocess
import sys

CHAPTERS = [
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
H_CHAPTER = "Introduction: Hierarchy of road users"

# (title, regex matched against the heading text in the annex part of the PDF)
ANNEXES = [
    ("You and your bicycle", r"^1\.\s*You and your bicycle"),
    ("Motorcycle licence requirements", r"^2\.\s*Motorcycle licence"),
    ("Motor vehicle documentation and learner drivers", r"^3\.\s*Motor vehicle documentation"),
    ("The road user and the law", r"^4\.\s*The road user and the law"),
    ("Penalties", r"^Annex 5\.\s*Penalties"),
    ("Vehicle maintenance, safety and security", r"^(6\.\s*)?Vehicle maintenance"),
    ("First aid on the road", r"^(7\.\s*)?First aid on the road"),
    ("Safety code for new drivers", r"^(8\.\s*)?Safety code for new drivers"),
    (None, r"^Further reading"),
]

# Facts that the PDF only shows as an image. Appended to the rule text and
# clearly attributed, so the reader (and the question generator) can use them.
SUPPLEMENTS = {
    "126": [
        "Typical stopping distances (from the diagram in the Code; thinking distance + braking distance = overall stopping distance)",
        "• 20 mph: 6 metres + 6 metres = 12 metres (40 feet)",
        "• 30 mph: 9 metres + 14 metres = 23 metres (75 feet)",
        "• 40 mph: 12 metres + 24 metres = 36 metres (118 feet)",
        "• 50 mph: 15 metres + 38 metres = 53 metres (175 feet)",
        "• 60 mph: 18 metres + 55 metres = 73 metres (240 feet)",
        "• 70 mph: 21 metres + 75 metres = 96 metres (315 feet)",
    ],
}

Z = "​"          # zero-width space: run boundary marker in this PDF
HEADING_H = 20        # font height of headings and above
CHAPTER_H = 30        # font height of chapter-level headings
SECTION_H = 26        # font height of section headings
TABLE_H = 13.5        # font height below which a line is table text
PARA_GAP = 28         # vertical gap that always starts a new paragraph
CELL_GAP = 13         # horizontal gap that separates table cells
FULL_WIDTH = 395      # a line ending left of this is "short"


def chapter_for(n):
    for lo, hi, name in CHAPTERS:
        if lo <= n <= hi:
            return name
    return "Other"


# ----------------------------------------------------------------- geometry

class Line:
    __slots__ = ("page", "y", "x0", "x1", "h", "words", "gap", "text")

    def __init__(self, page, words):
        self.page = page
        self.words = words                      # [(x0, x1, text)]
        self.y = min(w[3] for w in words)
        self.x0 = words[0][0]
        self.x1 = words[-1][1]
        self.h = max(w[4] for w in words)
        self.gap = None                         # distance from previous line, None across pages
        self.text = tidy(join_words(words).replace("\t", " "))


def read_words(pdf):
    xml = subprocess.run(["pdftotext", "-bbox-layout", pdf, "-"],
                         capture_output=True, text=True, check=True).stdout
    pages, cur = [], None
    word = re.compile(r'<word xMin="([\d.]+)" yMin="([\d.]+)" xMax="([\d.]+)" yMax="([\d.]+)">(.*?)</word>')
    for ln in xml.splitlines():
        if "<page " in ln:
            cur = []
            pages.append(cur)
            continue
        m = word.search(ln)
        if m and cur is not None:
            x0, y0, x1, y1 = (float(v) for v in m.groups()[:4])
            t = html.unescape(m.group(5)).replace(" ", " ")
            if t.replace(Z, "").strip() == "":
                continue
            cur.append((x0, x1, t, y0, y1 - y0))
    return pages


def read_lines(pdf):
    out = []
    for pi, words in enumerate(read_words(pdf)):
        rows = []
        for w in sorted(words, key=lambda w: (w[3], w[0])):
            if rows and abs(rows[-1][0] - w[3]) < 4:
                rows[-1][1].append(w)
            else:
                rows.append([w[3], [w]])
        prev = None
        for _, ws in rows:
            ws.sort()
            ln = Line(pi, ws)
            if ln.y < 60 and ln.text == "AAATHE":           # page header
                continue
            if "highwaycodeuk.co.uk" in ln.text:            # page footer
                continue
            ln.gap = None if prev is None else ln.y - prev
            prev = ln.y
            out.append(ln)
    return out


def join_words(words):
    """Join the words of a visual line. Words that touch are one word that the
    PDF split (drop capitals, kerning); a wide gap is a table cell boundary."""
    s, px = "", None
    for x0, x1, t in ((w[0], w[1], w[2]) for w in words):
        if px is not None:
            gap = x0 - px
            if gap >= CELL_GAP:
                s += "\t"
            elif gap >= 0.5:
                s += " "
        s += t
        px = x1
    return s


def tidy(s):
    """Turn run-boundary markers into spaces and repair punctuation spacing."""
    s = re.sub(r"(?<=\S)" + Z + r"+(?=\S)", " ", s)
    s = s.replace(Z, "")
    s = s.replace("●", "•")
    s = re.sub(r"[  ]+", " ", s)
    s = re.sub(r" ([,.;:!?)\]])", r"\1", s)
    s = re.sub(r"([(\[‘“]) ", r"\1", s)
    s = re.sub(r" ([’”])(?=[\s,.;:!?)]|$)", r"\1", s)
    s = re.sub(r"(?<=[a-z])([.,;:])(?=[A-Z][a-z])", r"\1 ", s)      # "repairs.A pavement"
    s = re.sub(r"(?<=\d)(mph|km/h)\b", r" \1", s)                    # 20mph -> 20 mph
    s = re.sub(r"(?<=\S)&(?= )", " &", s)                           # "23& 24" -> "23 & 24"
    s = re.sub(r"(?<= )&(?=\S)", "& ", s)
    return s.strip()


def cells(line):
    """Table cells of a line as [(x, text)]."""
    out, cur, cx, px = [], "", None, None
    for x0, x1, t, *_ in line.words:
        if px is not None and x0 - px >= CELL_GAP:
            out.append((cx, tidy(cur)))
            cur, cx = "", None
        elif px is not None and x0 - px >= 0.5:
            cur += " "
        if cx is None:
            cx = x0
        cur += t
        px = x1
    if cur:
        out.append((cx, tidy(cur)))
    return [(x, t) for x, t in out if t]


# --------------------------------------------------------------- paragraphs

BULLETS = ("•", "○")


def is_bullet(line):
    return line.text[:1] in BULLETS


def build_paragraphs(lines, numbered=False):
    """Re-flow visual lines into paragraphs, bullets and table rows."""
    paras = []          # strings; bullets start with "• " or "○ "
    in_table = [ln.h < TABLE_H for ln in lines]
    # a table's header row may be set in the body font: pull in the multi-cell
    # lines directly above a table block
    for i in range(len(lines) - 2, -1, -1):
        if in_table[i + 1] and not in_table[i] and lines[i].page == lines[i + 1].page \
                and len(cells(lines[i])) > 1 and not is_bullet(lines[i]):
            in_table[i] = True
    i = 0
    while i < len(lines):
        ln = lines[i]
        if in_table[i]:
            j = i
            while j < len(lines) and in_table[j]:
                j += 1
            paras.extend(build_table(lines[i:j]))
            i = j
            continue
        text = ln.text
        if is_bullet(ln):
            paras.append(text[0] + " " + text[1:].strip())
        elif numbered and re.match(r"^\d{1,2}\. [A-Z]", text):
            paras.append(text)               # numbered list item
        elif paras and continues(lines[i - 1] if i else None, ln, paras[-1]):
            paras[-1] += " " + text
        else:
            paras.append(text)
        i += 1
    return paras


def continues(prev, ln, last_para):
    """Does `ln` continue the paragraph that `prev` belongs to?"""
    if prev is None or prev.h < TABLE_H or len(cells(prev)) > 1 and not is_bullet(prev):
        return False
    if re.match(r"^Laws? [A-Z(]", ln.text):
        return False
    ended = bool(re.search(r"[.:!?)’”]$", prev.text))
    if ln.gap is None:                                   # page break
        if not ended:
            return True
        return prev.x1 >= FULL_WIDTH and not ln.text[:1].isupper()
    # some rules are set with wide line spacing: a lower-case line at the same
    # indent that follows an unfinished sentence is still the same paragraph
    if ln.gap < 32 and ln.text[:1].islower() and not ended and abs(ln.x0 - prev.x0) < 3:
        return True
    if ln.gap >= PARA_GAP:
        return False
    # a bullet's wrapped lines are indented further than the paragraph that follows it
    if last_para[:1] in BULLETS and not is_bullet(prev) and ln.x0 < prev.x0 - 8:
        return False
    if ln.text[:1].islower() and not ended:
        return True
    if ln.gap >= 23.5 and prev.x1 < FULL_WIDTH and not is_bullet(prev):
        return False
    return True


WORD_FIXES = {          # words the PDF breaks across lines inside narrow table cells
    "Built-u p": "Built-up", "carriagewa ys": "carriageways", "Motorw ays": "Motorways",
    "(km/h )": "(km/h)",
}


def table_columns(lines):
    """Column start positions: x positions where a word starts a cell (first on
    its line, or after more than a normal space) on several lines."""
    counts = {}
    for ln in lines:
        px = None
        for x0, x1, *_ in ln.words:
            if px is None or x0 - px >= 4.5:
                k = round(x0)
                counts[k] = counts.get(k, 0) + 1
            px = x1
    need = 3 if len(lines) >= 8 else 2
    cols = []
    for x in sorted(counts):
        n = sum(c for k, c in counts.items() if abs(k - x) <= 2)
        if n >= need and (not cols or x - cols[-1] > 20):
            cols.append(x)
    return cols or [round(lines[0].x0)]


def build_table(lines):
    """Render a table as one bullet per row: "label – header: value; ..."."""
    cols = table_columns(lines)
    if len(cols) < 2:                # small-print notes, not a table
        out, prev = [], None
        for ln in lines:
            if prev is not None and ln.gap is not None and ln.gap < 24:
                out[-1] += " " + ln.text
            else:
                out.append(ln.text)
            prev = ln
        return out

    def col_of(x):
        best = 0
        for k, c in enumerate(cols):
            if x >= c - 3:
                best = k
        return best

    rows, cur = [], None
    for ln in lines:
        placed = [(col_of(w[0]), w) for w in ln.words]
        if cur is None or (ln.gap is not None and ln.gap >= 24) or \
                (ln.gap is None and any(c > 0 for c, _ in placed)):
            cur = [[] for _ in cols]
            rows.append(cur)
        line_cells = [[] for _ in cols]
        for c, w in placed:
            line_cells[c].append(w)
        for c, ws in enumerate(line_cells):
            if ws:
                cur[c].append(tidy(join_words(ws).replace("\t", " ")))
    text_rows = []
    for r in rows:
        cells_ = [" ".join(c) for c in r]
        for bad, good in WORD_FIXES.items():
            cells_ = [c.replace(bad, good) for c in cells_]
        text_rows.append([tidy(c) for c in cells_])
    if not text_rows:
        return []
    header, body = text_rows[0], text_rows[1:]
    if body and body[0][0] == "Type of vehicle":           # units row of the speed limits table
        header = [header[0]] + [(a + " " + b).strip() for a, b in zip(header[1:], body[0][1:])]
        body = body[1:]
    units = " mph (km/h)"
    if all(h.endswith(units) for h in header[1:]):         # "30 (48)" -> "30 mph (48 km/h)"
        header = [header[0]] + [h[:-len(units)] for h in header[1:]]
        body = [[r[0]] + [re.sub(r"^(\d+)(†*) \((\d+)\)$", r"\1 mph (\3 km/h)\2", v) for v in r[1:]]
                for r in body]
    out = []
    for r in body:
        r = [r[0]] + [v.rstrip(".") for v in r[1:]]
        vals = ["%s: %s" % (h.rstrip("?:"), v) if h else v for h, v in zip(header[1:], r[1:]) if v]
        if r[0] and vals:
            out.append("• " + r[0] + " – " + "; ".join(vals))
        elif r[0] or vals:
            out.append("• " + (r[0] or "; ".join(vals)))
    return out


# The PDF lost the bullets of a few lists and prints them inline:
# "…you can - stop on the left… - negotiate the turn…". A dash straight after
# a bare modal ("you can", "you should") can only be such a list.
INLINE_LIST = re.compile(r"^(.*\byou (?:can|should|must|MUST|MUST NOT)) - (.+)$")


def split_inline_list(p):
    m = INLINE_LIST.match(p)
    if not m:
        return [p]
    items = [i.strip() for i in m.group(2).split(" - ")]
    if len(items) < 2 or not all(i[:1].islower() for i in items):
        return [p]
    return [m.group(1)] + ["• " + i for i in items]


def finish(paras, rule_id=None):
    paras = [q for p in paras for q in split_inline_list(p)]
    out = []
    for p in paras:
        p = re.sub(r"\s+", " ", p).strip()
        if not p:
            continue
        if re.match(r"^Rule (\d+|H\d): ", p):             # image caption
            continue
        if p.startswith(("Download ", "Read The Highway Code")):
            continue
        if p.startswith("This Highway Code applies to England, Scotland and Wales."):
            continue
        p = re.sub(r"\(?\bdownload (‘[^’]+’)\)?", lambda m: ("(see %s)" if m.group(0).startswith("(") else "see %s") % m.group(1), p)
        out.append(p)
    out.extend(SUPPLEMENTS.get(rule_id, []))
    return "\n".join(out)


# --------------------------------------------------------------------- main

NOT_TITLE = re.compile(r"\b(MUST|should|you|You|your|Do|DO|is|are|see|If|When|may|can)\b")


def title_of(text):
    """Rules often open with a short bold title sentence ("Stopping Distances.")."""
    m = re.match(r"^([A-Z][^.\n]{2,50})\.\s", text)
    if m and not NOT_TITLE.search(m.group(1)):
        return m.group(1)
    return ""


def heading_text(lines, i):
    """Merge consecutive heading lines starting at i; returns (text, next index)."""
    parts, h = [], lines[i].h
    while i < len(lines) and lines[i].h >= HEADING_H and abs(lines[i].h - h) < 3:
        if parts and (lines[i].gap is None or lines[i].gap >= 45):
            break
        parts.append(lines[i].text)
        i += 1
    return re.sub(r"\s+", " ", " ".join(parts)).strip(), i


def main(pdf, out):
    lines = read_lines(pdf)
    start = next(i for i, l in enumerate(lines) if l.text == "Hierarchy of Road Users")
    annex_start = next(i for i, l in enumerate(lines)
                       if i > start and l.h >= HEADING_H and l.text == "Annexes")

    # --- rules ---
    rules, cur, section, last, expected_h, pending_title = [], None, "", 0, 1, ""
    i = start + 1
    while i < annex_start:
        ln = lines[i]
        if ln.h >= HEADING_H:
            text, i = heading_text(lines, i)
            m = re.match(r"^\d{1,2}\.\s*(.+)$", text)
            pending_title = ""
            if m:
                section = m.group(1)
            elif ln.h >= CHAPTER_H:
                section = ""                 # chapter title
            elif ln.h >= SECTION_H:
                section = text               # unnumbered section heading ("Level crossings")
            else:
                pending_title = text         # minor heading: names the rule that follows
            cur = None                       # text between a heading and the next rule is intro blurb
            continue
        mh = re.match(r"^Rule H(\d)\b", ln.text)
        mr = re.match(r"^(\d{1,3})\.\s*(.*)$", ln.text)
        if mh and int(mh.group(1)) == expected_h and ln.x0 < 60:
            cur = {"id": "H" + mh.group(1), "chapter": H_CHAPTER, "section": "", "lines": [], "title": ""}
            rules.append(cur)
            expected_h += 1
            # "Rule H2 - Rule for drivers, ... horse" heading wraps onto following lines
            while " - " in ln.text and i + 1 < annex_start and lines[i + 1].gap is not None \
                    and lines[i + 1].gap < PARA_GAP and lines[i + 1].x0 < 60:
                i += 1
        elif mr and ln.x0 < 70 and last < 307 and int(mr.group(1)) in (last + 1, last + 2):
            n = int(mr.group(1))
            cur = {"id": str(n), "chapter": chapter_for(n), "section": section, "lines": [],
                   "title": pending_title}
            pending_title = ""
            rules.append(cur)
            last = n
            rest = mr.group(2).strip()
            if rest:
                first = Line.__new__(Line)
                for a in Line.__slots__:
                    setattr(first, a, getattr(ln, a))
                first.text = rest
                cur["lines"].append(first)
        elif cur is not None:
            cur["lines"].append(ln)
        i += 1

    out_rules = []
    for r in rules:
        text = finish(build_paragraphs(r["lines"]), r["id"])
        section = "" if r["section"] == r["chapter"] else r["section"]
        out_rules.append({"id": r["id"], "chapter": r["chapter"], "section": section,
                          "title": "" if r["id"][0] == "H" else (title_of(text) or r["title"]),
                          "text": text})

    # --- annexes ---
    marks = []                               # (annex index, first body line index)
    i = annex_start + 1
    want = 0
    while i < len(lines) and want < len(ANNEXES):
        if lines[i].h >= HEADING_H:
            text, j = heading_text(lines, i)
            if re.match(ANNEXES[want][1], text):
                marks.append((want, i, j))
                want += 1
            i = j
        else:
            i += 1
    annexes = []
    for k in range(len(marks) - 1):
        idx, _, body_start = marks[k]
        body_end = marks[k + 1][1]
        # sub-headings inside an annex stay as short paragraphs; chapter-level
        # headings ("Rules for motorcyclists") only introduce the next annex
        body = [l for l in lines[body_start:body_end] if l.h < CHAPTER_H]
        text = finish(build_annex(body))
        annexes.append({"id": "A%d" % (idx + 1), "chapter": "Annexes", "section": "",
                        "title": "Annex %d: %s" % (idx + 1, ANNEXES[idx][0]), "text": text})

    with open(out, "w") as f:
        json.dump({"rules": out_rules + annexes}, f, indent=1, ensure_ascii=False)
        f.write("\n")
    ids = {int(r["id"]) for r in out_rules if r["id"].isdigit()}
    print("rules:", len(out_rules), "annexes:", len(annexes))
    print("missing:", sorted(set(range(1, 308)) - ids))
    if len(annexes) != 8 or ids != set(range(1, 308)):
        sys.exit("extraction incomplete")


def build_annex(body):
    """Like build_paragraphs, but headings inside the annex become paragraphs."""
    paras, chunk = [], []
    i = 0
    while i < len(body):
        if body[i].h >= HEADING_H:
            if chunk:
                paras.extend(build_paragraphs(chunk, numbered=True))
                chunk = []
            text, i = heading_text(body, i)
            paras.append(text)
            continue
        chunk.append(body[i])
        i += 1
    if chunk:
        paras.extend(build_paragraphs(chunk, numbered=True))
    return paras


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
