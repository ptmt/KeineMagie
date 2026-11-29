"""Focused actual AppModel acceptance; all artifacts stay in this worktree."""
from pathlib import Path
from test_connection_lifecycle import main
if __name__ == '__main__':
    main(scratch=Path(__file__).resolve().parents[2]/'.build/km002/native-model',
         test_filter='km002|podcast|Podcast|overview|preparation|partialPodcast')
