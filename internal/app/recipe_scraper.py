import json
import re
import sys
from html.parser import HTMLParser
from urllib.parse import urlsplit


class ReelMetadata(HTMLParser):
    def __init__(self):
        super().__init__()
        self.values = {}

    def handle_starttag(self, tag, attrs):
        if tag == "meta":
            attrs = dict(attrs)
            key = attrs.get("property") or attrs.get("name")
            value = attrs.get("content")
            if key and value and value.strip():
                self.values.setdefault(key.lower(), value.strip())


def reel_recipe(markup):
    metadata = ReelMetadata()
    metadata.feed(markup)
    metadata.close()
    description = metadata.values.get("og:description", "")
    # Instagram may wrap the caption in an attribution and engagement counts.
    wrapped = re.fullmatch(
        r'[^\n]*\son (?:Instagram|[A-Za-z]+ \d{1,2}, \d{4}):\s*["“](.*)["”]\.?',
        description, re.DOTALL,
    )
    caption = wrapped.group(1).strip() if wrapped else description
    if not caption:
        return {}

    return {
        "Text": caption,
        "ImageURL": metadata.values.get("og:image", ""),
        "ReelCaption": True,
    }


def write_result(data):
    result = json.dumps(data, ensure_ascii=True)
    if len(result) > 64 * 1024:
        sys.exit(3)
    sys.stdout.write(result)


url = urlsplit(sys.argv[1])
if url.hostname in {"instagram.com", "www.instagram.com", "m.instagram.com"} and url.path.startswith("/reel/"):
    charset = sys.argv[2] or "utf-8"
    try:
        markup = sys.stdin.buffer.read().decode(charset, errors="replace")
    except LookupError:
        sys.exit(3)
    write_result(reel_recipe(markup))
    sys.exit()

try:
    from bs4 import UnicodeDammit
    from recipe_scrapers import scrape_html
    from recipe_scrapers._exceptions import RecipeScrapersExceptions
except ImportError:
    sys.exit(2)


def field(method, default=""):
    try:
        value = getattr(scraper, method)()
        return default if value is None else value
    except (AttributeError, LookupError, NotImplementedError, RecipeScrapersExceptions, TypeError, ValueError):
        return default


def duration(method):
    minutes = field(method, 0)
    if not isinstance(minutes, (int, float)) or minutes <= 0:
        return ""
    hours, remainder = divmod(int(minutes), 60)
    return " ".join(part for part in (f"{hours} h" if hours else "", f"{remainder} min" if remainder else "") if part)


def original_yield():
    value = scraper.schema.data.get("recipeYield") or scraper.schema.data.get("yield")
    if isinstance(value, list):
        labels = [str(item) for item in value if isinstance(item, (str, int, float))]
        return " / ".join(labels) or field("yields")
    return str(value) if isinstance(value, (str, int, float)) else field("yields")


try:
    html = UnicodeDammit(sys.stdin.buffer.read(), known_definite_encodings=[sys.argv[2]] if sys.argv[2] else [],
                        is_html=True).unicode_markup
    scraper = scrape_html(html, org_url=sys.argv[1], supported_only=False)
except (RecipeScrapersExceptions, ValueError):
    sys.exit(3)

language = scraper.schema.data.get("inLanguage") or field("language")
write_result({
    "Title": field("title"),
    "Text": field("description"),
    "Ingredients": "\n".join(field("ingredients", [])),
    "Instructions": field("instructions"),
    "Yield": original_yield(),
    "PrepTime": duration("prep_time"),
    "CookTime": duration("cook_time"),
    "TotalTime": duration("total_time"),
    "Language": language if isinstance(language, str) else "",
    "ImageURL": field("image"),
})
