import concurrent.futures
import json
import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class TestAdapter(unittest.TestCase):
    def test_sync(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'todos.md'
            env = dict(os.environ, NOODLE_TODOS_FILE=str(path), POKERBAY_MILESTONE='')

            def run(cmd, *args, **data):
                return subprocess.check_output(['adapters/backlog-' + cmd, *args],
                                               input=json.dumps(data), text=True, env=env)

            path.write_text(Path('todos.md').read_text().replace('[x]', '[ ]'))
            with concurrent.futures.ThreadPoolExecutor(5) as pool:
                list(pool.map(lambda i: run('done', str(i)), [2, 1, 1]))
                ids = list(pool.map(lambda i: int(run('add', title=f'new "{i}"')), range(8)))
            self.assertEqual(sorted(ids), list(range(22, 30)))
            self.assertIn('next-id: 30', path.read_text())
            self.assertEqual(json.loads(run('sync').splitlines()[0])['section'], 'Inbox')
            env['POKERBAY_MILESTONE'] = 'M1'
            ready = lambda: [json.loads(s)['id'] for s in run('sync').splitlines()]
            self.assertEqual(ready(), ['3', '4'])
            run('done', '3')
            self.assertEqual(ready(), ['4'])
            run('done', '4')
            self.assertEqual(ready(), ['5'])
            env['POKERBAY_MILESTONE'] = 'M2'
            self.assertEqual(ready(), [])
            env['POKERBAY_MILESTONE'] = 'M1'
            for i in range(5, 10):
                run('done', str(i))
            self.assertEqual(ready(), [])
            env['POKERBAY_MILESTONE'] = 'M2'
            for i in range(10, 22):
                env['POKERBAY_MILESTONE'] = 'M2' if i < 16 else 'M3' if i < 20 else 'M4'
                self.assertEqual(ready(), [str(i)])
                run('done', str(i))
            self.assertEqual(ready(), [])


if __name__ == '__main__':
    unittest.main()
