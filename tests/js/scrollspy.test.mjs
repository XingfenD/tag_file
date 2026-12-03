import test from 'node:test';
import assert from 'node:assert/strict';
import { loadCore } from './helpers.mjs';

function fakeObserver(instances) {
  return function Observer(cb) {
    this.cb = cb;
    this.targets = [];
    this.disconnected = false;
    this.observe = (el) => this.targets.push(el);
    this.disconnect = () => { this.disconnected = true; };
    instances.push(this);
  };
}

test('observeSections observes every target and reports only intersecting ids', () => {
  const instances = [];
  const s = loadCore(['scrollspy.js'], { IntersectionObserver: fakeObserver(instances) });
  const targets = [{ id: 'a' }, { id: 'b' }];
  const active = [];

  const disconnect = s.observeSections(targets, '-80px 0px -65% 0px', (id) => active.push(id));

  assert.equal(instances.length, 1);
  assert.deepEqual(instances[0].targets, targets);
  instances[0].cb([
    { isIntersecting: true, target: { id: 'a' } },
    { isIntersecting: false, target: { id: 'b' } },
  ]);
  assert.deepEqual(active, ['a']);

  disconnect();
  assert.equal(instances[0].disconnected, true);
});

test('observeSections returns a no-op disconnect when IntersectionObserver is missing', () => {
  const s = loadCore(['scrollspy.js'], {});
  const disconnect = s.observeSections([{ id: 'a' }], '-80px 0px -65% 0px', () => {});
  assert.equal(typeof disconnect, 'function');
  assert.doesNotThrow(disconnect);
});
