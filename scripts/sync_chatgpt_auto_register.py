#!/usr/bin/env python3
"""Sync iCloud cookies from chatgpt-auto-register into icloud-hme data/accounts.json.

Source cookies may be either the Playwright/browser-export list format used by
chatgpt-auto-register/icloud_browser_sync.py or a simple {name: value} object.
The icloud-hme Go service stores cookies as {name: value}, so this script keeps
cookie values only and preserves account metadata from config.json when present.
"""
from __future__ import annotations

import argparse
import json
import os
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

DEFAULT_SOURCE_ROOT = Path('/Users/joe/Documents/Work/Github/chatgpt-auto-register')
DEFAULT_DATA_DIR = Path(__file__).resolve().parents[1] / 'data'
DEFAULT_ACCOUNT_ID = 'acc_chatgpt_auto_register'


def load_json(path: Path, default: Any) -> Any:
    try:
        if path.exists():
            return json.loads(path.read_text(encoding='utf-8'))
    except Exception:
        pass
    return default


def normalize_host(value: str) -> str:
    text = str(value or '').strip().lower()
    if 'icloud.com.cn' in text:
        return 'icloud.com.cn'
    return 'icloud.com'


def cookie_map(raw: Any) -> dict[str, str]:
    out: dict[str, str] = {}
    if isinstance(raw, dict):
        # Also tolerate a wrapper such as {"cookies": [...]}.
        if isinstance(raw.get('cookies'), list):
            return cookie_map(raw['cookies'])
        for k, v in raw.items():
            if isinstance(v, dict):
                val = v.get('value')
            else:
                val = v
            if k and val is not None:
                out[str(k)] = str(val)
        return out
    if isinstance(raw, list):
        for item in raw:
            if not isinstance(item, dict):
                continue
            name = str(item.get('name') or '').strip()
            val = item.get('value')
            if name and val is not None:
                out[name] = str(val)
        return out
    raise ValueError('cookies 必须是 JSON 对象、Cookie 对象数组，或包含 cookies 数组的对象')


def is_icloud_email(email: str) -> bool:
    email = str(email or '').strip().lower()
    return email.endswith('@icloud.com') or email.endswith('@me.com') or email.endswith('@mac.com')


def main() -> int:
    ap = argparse.ArgumentParser(description='Sync chatgpt-auto-register iCloud cookies into icloud-hme')
    ap.add_argument('--source-root', default=str(DEFAULT_SOURCE_ROOT))
    ap.add_argument('--cookies', default='', help='默认读取 <source-root>/icloud_cookies.json')
    ap.add_argument('--config', default='', help='默认读取 <source-root>/config.json')
    ap.add_argument('--data-dir', default=str(DEFAULT_DATA_DIR))
    ap.add_argument('--account-id', default=DEFAULT_ACCOUNT_ID)
    ap.add_argument('--name', default='chatgpt-auto-register iCloud')
    ap.add_argument('--no-app-password', action='store_true', help='不同步 config.json 里的 icloud.pass')
    args = ap.parse_args()

    source_root = Path(args.source_root).expanduser().resolve()
    cookies_path = Path(args.cookies).expanduser().resolve() if args.cookies else source_root / 'icloud_cookies.json'
    config_path = Path(args.config).expanduser().resolve() if args.config else source_root / 'config.json'
    data_dir = Path(args.data_dir).expanduser().resolve()
    data_dir.mkdir(parents=True, exist_ok=True)
    accounts_path = data_dir / 'accounts.json'

    raw_cookies = load_json(cookies_path, None)
    if raw_cookies is None:
        raise SystemExit(f'未找到 cookies 文件: {cookies_path}')
    cookies = cookie_map(raw_cookies)
    if not cookies:
        raise SystemExit(f'未从 cookies 文件解析到 cookie: {cookies_path}')

    cfg = load_json(config_path, {})
    icloud_cfg = cfg.get('icloud') if isinstance(cfg, dict) and isinstance(cfg.get('icloud'), dict) else {}
    user_email = str(icloud_cfg.get('user') or '').strip()
    host = normalize_host(str(icloud_cfg.get('host') or 'icloud.com'))
    app_password = '' if args.no_app_password else str(icloud_cfg.get('pass') or '').strip()

    wrapper = load_json(accounts_path, {})
    if not isinstance(wrapper, dict):
        wrapper = {}
    accounts = wrapper.get('accounts')
    if not isinstance(accounts, dict):
        accounts = {}

    now = datetime.now(timezone.utc).isoformat()
    existing = accounts.get(args.account_id)
    if not isinstance(existing, dict):
        existing = {}

    acc = {
        'id': args.account_id,
        'name': existing.get('name') or args.name,
        'real_email': existing.get('real_email') or ('' if is_icloud_email(user_email) else user_email),
        'icloud_email': existing.get('icloud_email') or (user_email if is_icloud_email(user_email) else ''),
        'cookies': cookies,
        'host': host,
        'proxy': existing.get('proxy') or '',
        'app_password': existing.get('app_password') or app_password,
        'status': 'active',
        'alias_total': int(existing.get('alias_total') or 0),
        'alias_active': int(existing.get('alias_active') or 0),
        'last_validated': existing.get('last_validated') or '',
        'last_error': '',
        'created_at': existing.get('created_at') or now,
    }
    accounts[args.account_id] = acc
    wrapper['accounts'] = accounts
    wrapper['updated_at'] = now
    tmp = accounts_path.with_suffix('.json.tmp')
    tmp.write_text(json.dumps(wrapper, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    os.chmod(tmp, 0o600)
    tmp.replace(accounts_path)
    os.chmod(accounts_path, 0o600)

    print(json.dumps({
        'ok': True,
        'account_id': args.account_id,
        'cookies_count': len(cookies),
        'data_file': str(accounts_path),
        'host': host,
        'has_icloud_email': bool(acc['icloud_email']),
        'has_app_password': bool(acc['app_password']),
    }, ensure_ascii=False))
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
