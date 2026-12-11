import json
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path
from PIL import Image

REPO_ROOT = Path(__file__).resolve().parent.parent
SCRIPTS = REPO_ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import measure_blank  # noqa: E402


def make_png(path: Path, size=(640, 400), color=(220, 235, 240)):
    path.parent.mkdir(parents=True, exist_ok=True)
    Image.new("RGB", size, color).save(path)


class TestPythonManualScripts(unittest.TestCase):
    def setUp(self):
        self.td = tempfile.TemporaryDirectory()
        self.root = Path(self.td.name)
        self.manual = self.root / "docs" / "manual"
        self.chapters = self.manual / "chapters"
        self.figures = self.manual / "figures"
        self.chapters.mkdir(parents=True)
        self.figures.mkdir(parents=True)
        make_png(self.figures / "01-login.png")

    def tearDown(self):
        self.td.cleanup()

    def write_config(self, extra=None):
        cfg = {
            "title": "範例系統使用說明書",
            "subtitle": "測試副標",
            "org": "範例單位",
            "author": "測試作者",
            "versionDate": "2026-12-11",
            "url": "https://example.org",
            "accentColor": "028090",
            "chaptersDir": "chapters",
            "figuresDir": "figures",
            "outDir": ".",
            "bodyFontEastAsia": "微軟正黑體",
            "bodyFontLatin": "Arial",
            "terms": {"舊詞": "新詞"},
            "figurePlan": "",
            "photoCredits": "",
            "annotations": "",
        }
        if extra:
            cfg.update(extra)
        cfg_path = self.manual / "manual.config.json"
        cfg_path.write_text(json.dumps(cfg, ensure_ascii=False, indent=2), encoding="utf-8")
        return cfg_path

    def test_check_ignores_double_equals_in_code_and_quotes(self):
        cfg_path = self.write_config()
        (self.chapters / "00-前言.md").write_text(
            "# 前言\n\n"
            "判斷條件寫成 `a == b` 或引用「==」不會誤報，而 ==這個重要規則== 可以正常使用。\n",
            encoding="utf-8",
        )
        r = subprocess.run(
            [sys.executable, str(SCRIPTS / "check_manual.py"), "--config", str(cfg_path)],
            capture_output=True,
            text=True,
            encoding="utf-8",
        )
        self.assertEqual(r.returncode, 0, msg=r.stdout + r.stderr)

    def test_check_catches_unclosed_highlight_outside_code(self):
        cfg_path = self.write_config()
        (self.chapters / "00-前言.md").write_text(
            "# 前言\n\n"
            "這一段有 ==未閉合的重點標記。\n",
            encoding="utf-8",
        )
        r = subprocess.run(
            [sys.executable, str(SCRIPTS / "check_manual.py"), "--config", str(cfg_path)],
            capture_output=True,
            text=True,
            encoding="utf-8",
        )
        self.assertEqual(r.returncode, 1)
        self.assertIn("未閉合的 ==重點底線== 標記", r.stdout)

    def test_check_manifest_annotations_case_insensitive(self):
        manifest_path = self.root / "docs" / "ui-inventory" / "manifest.json"
        manifest_path.parent.mkdir(parents=True)
        manifest_path.write_text(
            json.dumps(
                {
                    "screens": [
                        {
                            "id": "01-login",
                            "chapter": 1,
                            "boxes": {
                                "A": {"x": 10, "y": 10, "width": 50, "height": 20},
                                "B": {"x": 80, "y": 10, "width": 50, "height": 20},
                            },
                        }
                    ]
                },
                ensure_ascii=False,
            ),
            encoding="utf-8",
        )
        cfg_path = self.write_config({"annotations": "../ui-inventory/manifest.json"})
        (self.chapters / "00-前言.md").write_text("# 前言\n\n本手冊說明系統操作。\n", encoding="utf-8")
        (self.chapters / "01-登入.md").write_text(
            "# 第 1 章 登入\n\n"
            "在畫面輸入帳號 (a) 並點擊「登入」(b) 按鈕 (圖 1.1)。\n\n"
            "![](../figures/01-login.png)\n\n"
            "圖 1.1. 登入畫面\n",
            encoding="utf-8",
        )
        r = subprocess.run(
            [sys.executable, str(SCRIPTS / "check_manual.py"), "--config", str(cfg_path)],
            capture_output=True,
            text=True,
            encoding="utf-8",
        )
        self.assertEqual(r.returncode, 0, msg=r.stdout + r.stderr)

        # Missing (b) must fail
        (self.chapters / "01-登入.md").write_text(
            "# 第 1 章 登入\n\n"
            "在畫面輸入帳號 (a) (圖 1.1)。\n\n"
            "![](../figures/01-login.png)\n\n"
            "圖 1.1. 登入畫面\n",
            encoding="utf-8",
        )
        r2 = subprocess.run(
            [sys.executable, str(SCRIPTS / "check_manual.py"), "--config", str(cfg_path)],
            capture_output=True,
            text=True,
            encoding="utf-8",
        )
        self.assertEqual(r2.returncode, 1)
        self.assertIn("標註 (b)", r2.stdout)

    def test_build_docx_highlight_and_modern_table_ooxml(self):
        cfg_path = self.write_config()
        style_path = self.manual / "manual.style.json"
        style_path.write_text(
            json.dumps(
                {
                    "highlightUnderlineColor": "F4B400",
                    "highlightBold": True,
                    "tableModern": True,
                },
                ensure_ascii=False,
            ),
            encoding="utf-8",
        )
        (self.chapters / "00-前言.md").write_text(
            "# 前言\n\n"
            "本系統具備 ==重要防退件提示== 與標準排版。\n\n"
            "| 欄位 | 說明 |\n"
            "|---|---|\n"
            "| 網址 | `https://example.org/docs/manual` |\n"
            "| 備註 | 這是 ==表格重點== 說明<br>第二行 |\n\n"
            "問：如何開始操作？\n\n"
            "答：請先登入系統。\n",
            encoding="utf-8",
        )
        (self.chapters / "01-登入.md").write_text(
            "# 第 1 章 登入\n\n"
            "開啟頁面 (圖 1.1)。\n\n"
            "![](../figures/01-login.png)\n\n"
            "圖 1.1. 登入畫面\n",
            encoding="utf-8",
        )
        r = subprocess.run(
            [
                sys.executable,
                str(SCRIPTS / "build_manual.py"),
                "--config",
                str(cfg_path),
                "--no-pdf",
            ],
            capture_output=True,
            text=True,
            encoding="utf-8",
        )
        self.assertEqual(r.returncode, 0, msg=r.stdout + r.stderr)
        docx_path = self.manual / "範例系統使用說明書.docx"
        self.assertTrue(docx_path.is_file())

        with zipfile.ZipFile(docx_path) as zf:
            doc_xml = zf.read("word/document.xml").decode("utf-8")
            styles_xml = zf.read("word/styles.xml").decode("utf-8")
            core_xml = zf.read("docProps/core.xml").decode("utf-8")

        self.assertIn('w:val="thick"', doc_xml)
        self.assertIn('w:color="F4B400"', doc_xml)
        self.assertIn('w:fill="EBF5F7"', doc_xml)
        self.assertIn('w:hangingChars="200"', doc_xml)
        self.assertIn('w:overflowPunct w:val="0"', styles_xml)
        self.assertIn('w:snapToGrid w:val="0"', styles_xml)
        self.assertNotIn("w:docGrid", doc_xml)
        self.assertIn("測試作者", core_xml)

    def test_measure_blank_reads_style_json(self):
        style_path = self.manual / "manual.style.json"
        style_path.write_text(
            json.dumps({"marginCm": 1.5, "bodySize": 12, "lineSpacing": 1.5}),
            encoding="utf-8",
        )
        margin_cm, chars_per_cm = measure_blank.load_style_metrics(style_path)
        self.assertAlmostEqual(margin_cm, 1.5)
        self.assertLess(chars_per_cm, 60)

        default_margin, default_chars = measure_blank.load_style_metrics(None)
        self.assertAlmostEqual(default_margin, 2.2)
        self.assertEqual(default_chars, 60)


if __name__ == "__main__":
    unittest.main()
