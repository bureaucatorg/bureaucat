export interface ReactionUser {
  id: string;
  username: string;
  first_name: string;
  last_name: string;
  avatar_url?: string;
}

export interface ReactionSummary {
  emoji: string;
  count: number;
  reacted: boolean;
  users: ReactionUser[];
}

export interface TaskReactions {
  task: ReactionSummary[];
  comments: Record<string, ReactionSummary[]>;
}
