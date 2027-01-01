"""Noodle Markdown adapter. Read one snapshot, serialize writers across renames."""
import fcntl
import json
import os
from pathlib import Path
import re
import sys
import tempfile

TASK = re.compile(r'^(\d+)\. \[([ xX])\] (.*)$')
NEXT = re.compile(r'<!-- next-id: *(\d+) -->')
META = re.compile(r'#[\w-]+|~(?:small|medium|large)|\[\[plans/[^\]]+\]\]')
REQUIRES = {3: [2], 4: [2], 5: [3, 4], 6: [5], 7: [1, 6], 8: [7], 9: range(1, 9),
            10: range(1, 10), 11: [10], 12: [11], 13: [12], 14: [13], 15: [14],
            16: range(1, 16), 17: [16], 18: [17], 19: [18], 20: range(1, 20), 21: [20]}


def tasks(lines):
    section = ''
    result = {}
    for index, line in enumerate(lines):
        if line.startswith('## '):
            section = line[3:].strip()
        match = TASK.match(line)
        if not match:
            continue
        key, mark, raw = match.groups()
        if int(key) in result:
            sys.exit('duplicate task ' + key)
        task = dict(id=key, status='open' if mark == ' ' else 'done',
                    section=section, title=' '.join(META.sub('', raw).split()), tags=[])
        for token in META.findall(raw):
            if token.startswith('#'):
                task['tags'].append(token[1:])
            elif token.startswith('~'):
                task['estimate'] = token[1:]
            else:
                task['plan'] = 'brain/' + token[2:-2] + '.md'
        result[int(key)] = (index, task)
    return result


def field(obj, name, default=''):
    value = obj.get(name) or default
    if not isinstance(value, str) or not value.strip() or len(value.splitlines()) != 1:
        sys.exit('invalid ' + name)
    return value.strip()


def change(op, lines, items):
    if op == 'add':
        obj = json.load(sys.stdin)
        title, section = field(obj, 'title'), field(obj, 'section', 'Inbox')
        key = max(items, default=0) + 1
        for i, line in enumerate(lines):
            if match := NEXT.fullmatch(line):
                key = max(key, int(match[1]))
                lines[i] = f'<!-- next-id: {key+1} -->'
                break
        else:
            lines[1:1] = ['', f'<!-- next-id: {key+1} -->']
        heading = '## ' + section
        if heading not in lines:
            lines.extend(['', heading, ''])
        pos = lines.index(heading) + 1
        while pos < len(lines) and not lines[pos].startswith('## '):
            pos += 1
        lines[pos:pos] = [f'{key}. [ ] {title}', '']
        return key
    key = int(sys.argv[2])
    if key not in items or op not in ('edit', 'done'):
        sys.exit('unknown task or operation')
    idx, task = items[key]
    if op == 'done':
        lines[idx] = lines[idx].replace('[ ]', '[x]', 1) if task['status'] == 'open' else lines[idx]
    else:
        title = field(json.load(sys.stdin), 'title')
        metadata = META.findall(lines[idx])
        if not META.search(title) and metadata:
            title += ' ' + ' '.join(metadata)
        lines[idx] = lines[idx].split('] ', 1)[0] + '] ' + title


def main():
    op = sys.argv[1]
    path = Path(os.getenv('NOODLE_TODOS_FILE') or 'todos.md').resolve()
    scope = os.getenv('POKERBAY_MILESTONE')
    if op == 'sync':
        items = tasks(path.read_text().splitlines()) if path.exists() else {}
        done = {i for i, (_, item) in items.items() if item['status'] == 'done'}
        for i, (_, item) in items.items():
            if scope and (not item['section'].startswith(scope + ' ') or i in done
                          or not done.issuperset(REQUIRES.get(i, []))):
                continue
            print(json.dumps(item, ensure_ascii=False))
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    directory = os.open(path.parent, os.O_RDONLY)
    fcntl.flock(directory, fcntl.LOCK_EX)
    old = path.read_text() if path.exists() else '# Todos\n\n## Inbox\n'
    lines = old.splitlines()
    key = change(op, lines, tasks(lines))
    new = '\n'.join(lines) + '\n'
    if new != old:
        with tempfile.NamedTemporaryFile('w', dir=path.parent, delete=False) as tmp:
            tmp.write(new)
            if path.exists():
                os.fchmod(tmp.fileno(), path.stat().st_mode & 0o777)
            tmp.flush()
            os.fsync(tmp.fileno())
        os.replace(tmp.name, path)
        os.fsync(directory)
    os.close(directory)
    if key:
        print(key)


if __name__ == '__main__':
    main()
