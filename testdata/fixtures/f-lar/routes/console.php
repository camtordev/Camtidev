<?php

use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schedule;

// Every-minute scheduled task: leaves one row per run (D-05). Camtidev runs schedule:run on each tick.
Schedule::call(function () {
    DB::table('scheduled_ticks')->insert(['ran_at' => now()]);
})->everyMinute()->name('record-tick');
