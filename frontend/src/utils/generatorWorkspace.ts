export interface WorkspaceMessage {
  id: string;
  role: 'user' | 'assistant' | 'system';
  content: string;
  timestamp: string;
  status?: 'streaming' | 'complete' | 'stopped' | 'error';
  error?: string;
}

export interface GeneratorTask {
  id: string;
  generatorId?: number;
  generatorName?: string;
  title: string;
  prompt: string;
  values: Record<string, string>;
  model?: string;
}

export interface WorkspaceSession {
  id: string;
  title: string;
  messages: WorkspaceMessage[];
  generatorId?: number;
  generatorName?: string;
  updatedAt: string;
  task?: GeneratorTask;
  favorite?: boolean;
}

export const workspaceId = () => crypto.randomUUID();

// Older records may contain several retries for one prompt. Only the latest
// usable answer belongs in the next request, never several assistant turns.
export function conversationContext(messages: WorkspaceMessage[]): WorkspaceMessage[] {
  const context: WorkspaceMessage[] = [];
  for (const part of messages) {
    if (!part.content.trim() || (part.role === 'assistant' && part.status === 'error')) continue;
    const previous = context[context.length - 1];
    if (part.role === 'assistant' && previous?.role === 'assistant') context[context.length - 1] = part;
    else context.push(part);
  }
  return context;
}

export function branchConversation(source: WorkspaceSession): WorkspaceSession {
  const id = workspaceId();
  return {
    ...source,
    id,
    title: `${source.title.replace(/ · 分支(?: \d+)?$/, '')} · 分支`,
    favorite: false,
    updatedAt: new Date().toISOString(),
    task: source.task ? { ...source.task, id, values: { ...source.task.values } } : undefined,
    messages: source.messages.map(part => ({
      ...part,
      id: workspaceId(),
      status: part.status === 'streaming' ? 'stopped' : part.status,
    })),
  };
}

// Keep the existing key and records so the redesigned workspace retains old outputs.
export function readWorkspaceSessions(): WorkspaceSession[] {
  try {
    const saved = JSON.parse(localStorage.getItem('ai_chat_sessions') || '[]');
    if (!Array.isArray(saved)) return [];
    return saved.filter(item => item && typeof item.id === 'string' && Array.isArray(item.messages))
      .map(item => ({
        ...item,
        messages: item.messages.filter((message: WorkspaceMessage) => message && typeof message.content === 'string')
          .map((message: WorkspaceMessage) => message.status === 'streaming' ? { ...message, status: 'stopped' } : message),
      }))
      .sort((a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime());
  } catch { return []; }
}

export function sessionPreview(session: WorkspaceSession): string {
  const userMsg = [...session.messages].reverse().find(message => message.role === 'user' && message.content.trim());
  if (userMsg) {
    return userMsg.content.replace(/[#*`>\r\n]+/g, ' ').trim().slice(0, 110);
  }
  if (session.task?.values?.idea) {
    return session.task.values.idea.replace(/[#*`>\r\n]+/g, ' ').trim().slice(0, 110);
  }
  if (session.task?.prompt) {
    return session.task.prompt.replace(/[#*`>\r\n]+/g, ' ').trim().slice(0, 110);
  }
  const firstUser = session.messages.find(m => m.role === 'user');
  if (firstUser?.content) {
    return firstUser.content.replace(/[#*`>\r\n]+/g, ' ').trim().slice(0, 110);
  }
  return '暂无提问内容';
}

export function historyGroup(date: string): string {
  const current = new Date();
  const target = new Date(date);
  if (target.toDateString() === current.toDateString()) return '今天';
  current.setDate(current.getDate() - 1);
  return target.toDateString() === current.toDateString() ? '昨天' : '更早';
}
