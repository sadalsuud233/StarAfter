"""Index public, root-endorsed statements for the signer. Go verifies every proof."""
import json
import os
from pathlib import Path
import re
import sys

def index(catalogs, folder):
    for catalog in catalogs:
        for entry in catalog["review"]["entries"]:
            digest = entry["sha256"]
            if not re.fullmatch("[0-9a-f]{64}", digest):
                raise ValueError("invalid catalog digest")
            path = folder / (digest + ".json")
            with path.open("x", encoding="utf8") as out:
                json.dump(catalog, out)

if __name__ == "__main__":
    index(json.loads(os.environ["CATALOGS"]), Path(sys.argv[1]))
