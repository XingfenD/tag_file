import test from 'node:test';
import assert from 'node:assert/strict';
import { mountAlpine } from './helpers.mjs';

test('groups page reads groups from the detail response, not a second request', async () => {
  const calls = [];
  const { obj } = mountAlpine('pages/file/groups.js', 'fileGroupsPage', {
    stubs: {
      API: {
        fileDetail: async (path) => {
          calls.push({ detail: path });
          return { ok: true, detail: { file: { name: 'a.jpg' }, groups: [{ id: 7, name: '默认' }] } };
        },
        get: async (url) => {
          calls.push({ get: url });
          return { ok: true };
        },
      },
    },
  });
  obj.filePath = 'dir/a.jpg';

  await obj.load();

  assert.deepEqual(calls, [{ detail: 'dir/a.jpg' }]);
  assert.equal(obj.groups.length, 1);
  assert.equal(obj.error, '');
  assert.equal(obj.loading, false);
});
