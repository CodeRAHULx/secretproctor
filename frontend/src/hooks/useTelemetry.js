import { useState, useEffect, useRef, useCallback } from 'react';
import { api } from '../services/api';
import { API_BASE_URL } from '../config';

const initialChecks = [
  ['Tab focus', 'Focused', 'ok'],
  ['Clipboard', 'Normal', 'ok']
];

export function useTelemetry(session, addLog, userId, connectionId) {
  const [threats, setThreats] = useState([]);
  const [checks, setChecks] = useState(initialChecks);
  const [logs, setLogs] = useState([]);
  const [elapsed, setElapsed] = useState(0);
  const [nativeDetectorStatus, setNativeDetectorStatus] = useState('Checking');
  const threatKey = useRef('');

  // SSE Watchdog Telemetry Stream
  useEffect(() => {
    if (!session) return;
    const timer = setInterval(() => setElapsed((v) => v + 1), 1000);
    const source = new EventSource(`${API_BASE_URL}/api/telemetry/stream`);

    source.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data);
        const detected = data.threats || [];
        const key = detected.map((item) => item.hwnd || item.pid).join(',');
        setThreats(detected);
        setNativeDetectorStatus(data.detectorDisabled ? 'Unavailable' : 'Running on backend host');
        if (key && key !== threatKey.current && detected[0]) {
          addLog?.(`Threat detected: ${detected[0].title || detected[0].path || 'Stealth window'}`, 'alert');
        }
        threatKey.current = key;
      } catch {}
    };

    return () => {
      clearInterval(timer);
      source.close();
    };
  }, [session, addLog]);

  // Tab focus & paste protection + report to server
  useEffect(() => {
    if (!session) return;
    const focus = () => {
      const lost = document.hidden;
      setChecks((old) => old.map((check) => (
        check[0] === 'Tab focus' ? [check[0], lost ? 'Lost' : 'Focused', lost ? 'fail' : 'ok'] : check
      )));
      if (lost) {
        addLog?.('Tab focus lost (switched app or tab).', 'warn');
        api.reportTelemetry({
          roomId: session.sessionId,
          userId,
          connectionId,
          source: 'browser-watchdog',
          threats: [{ title: 'Tab Focus Lost / Window Switched', pid: 0, path: 'Browser Event' }],
          checks: [['Tab focus', 'Lost', 'fail']]
        }).catch(() => {});
      }
    };
    const paste = (event) => {
      const text = event.clipboardData?.getData('text') || '';
      if (text.length > 30) {
        setChecks((old) => old.map((check) => (
          check[0] === 'Clipboard' ? [check[0], 'Bulk paste', 'fail'] : check
        )));
        addLog?.(`Large paste detected (${text.length} characters).`, 'warn');
        api.reportTelemetry({
          roomId: session.sessionId,
          userId,
          connectionId,
          source: 'browser-watchdog',
          threats: [{ title: `Suspicious Bulk Paste (${text.length} chars)`, pid: 0, path: 'Clipboard Event' }],
          checks: [['Clipboard', 'Bulk paste', 'fail']]
        }).catch(() => {});
      }
    };
    document.addEventListener('visibilitychange', focus);
    document.addEventListener('paste', paste);
    return () => {
      document.removeEventListener('visibilitychange', focus);
      document.removeEventListener('paste', paste);
    };
  }, [session, addLog, userId, connectionId]);

  const exportAudit = useCallback(async (extraData = {}) => {
    if (!session) return;
    const payload = {
      sessionId: session.sessionId,
      participant: session.participantName,
      role: session.role,
      authProvider: session.authProvider,
      timestamp: new Date().toISOString(),
      nativeHostDetections: threats,
      browserChecks: checks,
      detectionScope: 'Native detector observes only the backend host; browser checks are client-reported telemetry.',
      incidentLogs: logs,
      ...extraData
    };
    await api.saveAudit(payload).catch(() => {});
    const url = URL.createObjectURL(new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = `securemeet-audit-${session.sessionId}-${Date.now()}.json`;
    a.click();
    URL.revokeObjectURL(url);
    addLog?.('Audit report exported.', 'info');
  }, [session, threats, checks, logs, addLog]);

  return {
    threats,
    checks,
    logs,
    setLogs,
    elapsed,
    setElapsed,
    nativeDetectorStatus,
    exportAudit
  };
}
