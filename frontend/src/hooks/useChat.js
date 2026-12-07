import { useState, useCallback } from 'react';
import { api } from '../services/api';

export function useChat(currentRoomId, clientId, identity) {
  const [messages, setMessages] = useState([]);

  const addMessage = useCallback((msg) => {
    setMessages((prev) => [...prev, msg]);
  }, []);

  const clearMessages = useCallback(() => {
    setMessages([]);
  }, []);

  const sendChatMessage = useCallback(async (text) => {
    if (!text || !text.trim() || !currentRoomId.current) return;
    try {
      await api.sendChat({
        roomId: currentRoomId.current,
        message: {
          senderId: clientId,
          senderName: identity?.name || 'Participant',
          senderPicture: identity?.picture || '',
          text: text.trim()
        }
      });
    } catch {}
  }, [currentRoomId, clientId, identity]);

  return {
    messages,
    setMessages,
    addMessage,
    clearMessages,
    sendChatMessage
  };
}
