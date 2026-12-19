<?php

namespace App\Console\Commands;

use Illuminate\Console\Command;

class Reindex extends Command
{
    protected $signature = 'app:reindex {--resources= : list} {--modes=} {--tags=}';

    public function handle(): int
    {
        $resources = $this->option('resources');
        $resources = explode(',', $resources);
        $resources = array_filter(array_map(function ($resource) {
            $resource = trim($resource);

            return in_array($resource, ['folders', 'files', 'file-content', 'all']) ? $resource : null;
        }, $resources));

        foreach (explode(',', $this->option('modes')) as $mode) {
            if (!in_array($mode, ['fast', 'slow', 'safe'])) {
                return 1;
            }
        }

        collect(explode(',', $this->option('tags')))->each(fn ($tag) => $tag === 'hot' || $tag === 'cold');

        return count($resources);
    }
}
