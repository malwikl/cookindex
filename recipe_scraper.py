import json
import sys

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
result = json.dumps({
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
}, ensure_ascii=True)
if len(result) > 64 * 1024:
    sys.exit(3)
sys.stdout.write(result)
