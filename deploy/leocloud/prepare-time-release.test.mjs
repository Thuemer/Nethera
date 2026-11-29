import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';
const repo = resolve(dirname(fileURLToPath(import.meta.url)), '../..');
const git = (...args) => execFileSync('git', args, {cwd:repo,maxBuffer:100*1024*1024});
const text = (root, path) => readFileSync(join(root,path),'utf8');

test('combined release preserves verified login and DNS/time baseline while adding priority', () => {
  const temp=mkdtempSync(join(tmpdir(),'nethera-release-check-'));
  try {
    const baseline=join(temp,'baseline'), combined=join(temp,'combined');
    // Reconstruct the last verified release using its original generator and immutable commit.
    const old=git('show','52c9989:deploy/leocloud/prepare-time-release.mjs').toString()
      .replace("const repo = resolve(dirname(fileURLToPath(import.meta.url)), '../..');",`const repo = ${JSON.stringify(repo)};`);
    execFileSync('node',['--input-type=module','-e',`process.argv=['node','baseline',${JSON.stringify(baseline)},'52c9989'];\n${old}`],{cwd:repo});
    execFileSync('node',['deploy/leocloud/prepare-time-release.mjs',combined,'WORKTREE'],{cwd:repo});
    const account=text(combined,'Applikation/account.js');
    assert.equal(account,text(baseline,'Applikation/account.js'));
    assert.equal(createHash('sha256').update(account).digest('hex'),'8912b216f8c534c814434cc235ceb988f20bae0a0bafc41fe85473e4328a3b2f');
    const files=root=>readdirSync(root,{recursive:true,withFileTypes:true})
      .filter(e=>e.isFile()).map(e=>join(e.parentPath||e.path,e.name));
    const allowed=new Set(['Applikation/nethera-time.js','Applikation/overview.js','Applikation/overview.html','Applikation/devices.html','Applikation/network-status.js','Applikation/network-status.html','Applikation/components.js','Applikation/traffic.js','Applikation/traffic.html','Applikation/topology-model.js','Applikation/topologie_custom.js','Applikation/topologie_custom.html','Applikation/api.js','Applikation/tests/nethera-time.test.cjs','Applikation/devices.js','Applikation/devices.css','Applikation/configuration.html','Applikation/configuration.js','Applikation/configuration.css','Applikation/tests/configuration.test.cjs','Applikation/tests/configuration-changes.test.cjs','Applikation/nethera-select.js','Applikation/nethera-select.css','Applikation/time-limits.html','Applikation/time-limits.js','Applikation/security.html','Applikation/security.js','Applikation/tests/rules.test.cjs','Applikation/tests/presentation-browser.cjs']);
    for (const name of ['dashboard-display', 'data-source', 'network-status', 'router-control']) {
      const path = `Applikation/tests/${name}.test.cjs`;
      allowed.add(path);
      assert.equal(text(combined,path),text(repo,path),path);
    }
    for (const path of ['Applikation/nethera-theme.css', 'Applikation/topologie.css', 'Applikation/tests/topology-browser.cjs']) {
      allowed.add(path);
      assert.equal(text(combined,path),text(repo,path),path);
    }
    for(const file of files(join(baseline,'Applikation'))){
      const relative=file.slice(baseline.length+1);
      if(!allowed.has(relative)) assert.deepEqual(readFileSync(join(combined,relative)),readFileSync(file),relative);
    }
    for(const path of ['boundary/SecurityStateResource.java','control/DnsDesiredState.java','model/SecurityPreset.java',
      'control/TimeControlPublisher.java','control/TimeControlStatus.java','boundary/DeviceTimeLimitsResource.java']){
      assert.equal(text(combined,'Backend/Nethera/src/main/java/at/htlleonding/'+path),text(baseline,'Backend/Nethera/src/main/java/at/htlleonding/'+path),path);
    }
    assert.ok(text(combined,'Backend/Nethera/src/main/resources/application.properties').startsWith(text(baseline,'Backend/Nethera/src/main/resources/application.properties')));
    assert.match(text(combined,'Backend/Nethera/src/main/resources/application.properties'), /router-settings-config.retain=false/);
    for (const path of ['Applikation/nethera-select.js','Applikation/nethera-select.css','Applikation/time-limits.html','Applikation/time-limits.js']) {
      assert.equal(text(combined,path),readFileSync(join(repo,path),'utf8'),path);
    }
    const resource=text(combined,'Backend/Nethera/src/main/java/at/htlleonding/boundary/RouterControlResource.java');
    assert.doesNotMatch(resource,/CurrentRouter|currentRouter/);
    assert.match(resource,/device\.getRouter\(\)\.getId\(\) != routerId/);
    assert.match(resource,/boolean timeControl, boolean devicePriority/);
    assert.match(resource,/@Authenticated\s+@PUT/);
    const settings=text(combined,'Backend/Nethera/src/main/java/at/htlleonding/boundary/RouterSettingsResource.java');
    assert.doesNotMatch(settings,/CurrentRouter|currentRouter/);assert.match(settings,/@Authenticated/);
    for (const path of ['boundary/RouterSettingsResource.java', 'control/SettingsControlService.java']) {
      const adapted=text(combined,'Backend/Nethera/src/main/java/at/htlleonding/'+path);
      assert.doesNotMatch(adapted,/Config c WHERE c\.routerId/);
      assert.match(adapted,/SELECT c FROM Config c ORDER BY c\.id/);
      assert.match(adapted,/setMaxResults\(1\)/);
    }
    const sharedTest=text(combined,'Backend/Nethera/src/test/java/at/htlleonding/mqtt/RouterSettingsControlIT.java');
    assert.doesNotMatch(sharedTest,/TestRouters/);
    assert.match(sharedTest,/anotherAuthenticatedAccountUsesTheSharedRouter/);
    assert.match(sharedTest,/put\("\/api\/router-settings\/adblock"\)/);
    const telemetry=text(combined,'Backend/Nethera/src/main/java/at/htlleonding/mqtt/TelemetryMessageHandler.java');
    assert.match(telemetry,/control\|time\|priority/);
    for (const path of ['src/main/java/at/htlleonding/telemetry/DeviceIngestor.java', 'src/test/java/at/htlleonding/telemetry/DeviceIngestorTest.java']) {
      assert.equal(text(combined,'Backend/Nethera/'+path),text(repo,'Backend/Nethera/'+path));
    }
    const manifest=JSON.parse(text(combined,'release-source.json'));
    for(const suffix of ['PriorityControlService.java','DevicePriority.java','20261127_device_priority.sql','PriorityTimeControlIT.java','PriorityBandwidthResource.java','20261127_priority_bandwidth.sql','RouterSettingsResource.java','20261129_router_settings.sql']){
      assert.ok(manifest.files.some(f=>f.endsWith(suffix)),suffix);
    }
    assert.deepEqual(manifest.adapters,['time-schedules-cloud.patch','priority-cloud.patch','router-settings-shared-router']);
  } finally {rmSync(temp,{recursive:true,force:true});}
});

test('consistency release changes only reviewed frontend files from the running cloud baseline', () => {
  const temp = mkdtempSync(join(tmpdir(), 'nethera-consistency-release-'));
  try {
    const baseline = join(temp, 'baseline'), combined = join(temp, 'combined');
    const old = git('show', '164201c:deploy/leocloud/prepare-time-release.mjs').toString()
      .replace("const repo = resolve(dirname(fileURLToPath(import.meta.url)), '../..');", `const repo = ${JSON.stringify(repo)};`);
    execFileSync('node', ['--input-type=module', '-e', `process.argv=['node','baseline',${JSON.stringify(baseline)},'164201c'];\n${old}`], {cwd:repo});
    execFileSync('node', ['deploy/leocloud/prepare-time-release.mjs', combined, 'WORKTREE'], {cwd:repo});
    const reviewed = new Set(['configuration.css', 'configuration.html', 'nethera-select.css',
      'nethera-theme.css', 'security.html', 'security.js', 'topologie.css', 'topologie_custom.html', 'topologie_custom.js']
      .map(file => `Applikation/${file}`));
    const files = root => readdirSync(root, {recursive:true, withFileTypes:true})
      .filter(e => e.isFile()).map(e => join(e.parentPath || e.path, e.name).slice(root.length + 1))
      .filter(file => !file.startsWith('Applikation/tests/') && file !== 'release-source.json').sort();
    assert.deepEqual(files(combined), files(baseline), 'No unexpected production files');
    for (const file of files(baseline)) {
      if (reviewed.has(file)) assert.equal(text(combined, file), text(repo, file), file);
      else assert.deepEqual(readFileSync(join(combined, file)), readFileSync(join(baseline, file)), file);
    }
  } finally { rmSync(temp, {recursive:true, force:true}); }
});
