import React, { useState, useRef, useEffect } from 'react';
import {
  Send,
  X,
  MessageSquare
} from 'lucide-react';

export function ChatPanel({ meeting, onClose }) {
  const [text, setText] = useState('');
  const messagesEndRef = useRef(null);
  const inputRef = useRef(null);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [meeting.messages]);

  const handleSubmit = (event) => {
    event.preventDefault();
    if (!text.trim()) return;
    meeting.sendChatMessage(text.trim());
    setText('');
    inputRef.current?.focus();
  };

  return (
    <aside className="sidebar-drawer chat-drawer">
      <div className="sidebar-drawer-header">
        <span className="sidebar-drawer-title">
          In-call messages {meeting.messages.length > 0 && <span className="msg-count">{meeting.messages.length}</span>}
        </span>
        <button className="btn-close-drawer" onClick={onClose} aria-label="Close chat">
          <X size={18} strokeWidth={2} />
        </button>
      </div>

      <div className="chat-panel">
        <div className="chat-header">
          <span className="chat-header-title">Live Chat</span>
          <p className="chat-subtext">Messages visible to everyone in this call.</p>
        </div>

        <div className="chat-messages-list">
          {meeting.messages.length === 0 ? (
            <div className="empty-chat">
              <MessageSquare size={36} strokeWidth={1.5} color="var(--gm-text-secondary)" />
              <p>No messages yet. Send a message to start the conversation!</p>
            </div>
          ) : (
            meeting.messages.map((message) => (
              <div className="chat-msg-item" key={message.id}>
                <div className="chat-msg-header">
                  <span className="chat-sender">{message.senderName}</span>
                  <time className="chat-time">{message.timestamp}</time>
                </div>
                <p className="chat-text">{message.text}</p>
              </div>
            ))
          )}
          <div ref={messagesEndRef} />
        </div>

        <form className="chat-input-form" onSubmit={handleSubmit}>
          <input
            ref={inputRef}
            type="text"
            className="chat-input"
            placeholder="Send a message to everyone"
            value={text}
            onChange={(event) => setText(event.target.value)}
          />
          <button
            type="submit"
            className="btn-send-chat"
            disabled={!text.trim()}
            title="Send a message"
          >
            <Send size={18} strokeWidth={2} />
          </button>
        </form>
      </div>
    </aside>
  );
}
