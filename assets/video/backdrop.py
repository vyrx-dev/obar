"""Sharp wallpaper plates and matched compositor samples."""

from native import BASE, WORK
from PIL import Image, ImageEnhance, ImageFilter, ImageOps

W, H = 1920, 1080
PHOTOS = {
    "forest": "forest-4.jpg",
    "grove": "cozy-fall-wallpaper-3840x2160-crisp-air-autumn-landscape-28161.jpg",
    "meadow": "cozy-fall-wallpaper-3840x2160-peaceful-meadow-warm-tones-28162.jpg",
}


def plates(folder):
    walls = {
        name: Image.open(BASE / "art" / f"{name}.webp").convert("RGB")
        for name in ("aurora", "solstice")
    }
    for key, name in PHOTOS.items():
        if folder and (folder / name).is_file():
            walls[key] = Image.open(folder / name).convert("RGB")
            if key == "forest":
                walls[key] = ImageEnhance.Brightness(walls[key]).enhance(1.38)
        else:
            fallback = {"forest": "aurora", "meadow": "solstice", "grove": "aurora"}[
                key
            ]
            walls[key] = ImageOps.mirror(walls[fallback])
            if key == "grove":
                walls[key] = ImageEnhance.Color(walls[key]).enhance(0.3)
    folder = WORK / "thumbs"
    folder.mkdir(exist_ok=True, parents=True)
    result = {}
    for name, im in walls.items():
        sharp = ImageOps.fit(im, (W, H), Image.Resampling.LANCZOS)
        sharp.resize((640, 360), Image.Resampling.LANCZOS).save(folder / f"{name}.png")
        detail = (
            ImageOps.fit(im, (W * 2, H * 2), Image.Resampling.LANCZOS)
            if im.width >= W * 2
            else sharp
        )
        result[name] = sharp, sharp.filter(ImageFilter.GaussianBlur(26)), detail
    return result
