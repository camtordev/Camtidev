<?php

namespace App\Jobs;

use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Queue\Queueable;
use Illuminate\Support\Facades\DB;

// Queued on the database queue when a customer is created or updated; a worker processes it.
class RecordCustomerActivity implements ShouldQueue
{
    use Queueable;

    public function __construct(public int $customerId, public string $action)
    {
    }

    public function handle(): void
    {
        DB::table('activity_log')->insert(['customer_id' => $this->customerId, 'action' => $this->action]);
    }
}
