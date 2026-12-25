package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/lisboon/lexy/internal/matchmaking"
	"github.com/lisboon/lexy/internal/matchmaking/simulation"
)

func writeReport(output io.Writer, configured matchmaking.Rules, all []*scenario) error {
	rows := []string{fmt.Sprintf("Queue %s, one simulated day", configured.Name), ""}
	if report := all[0].report; report != nil {
		rows = slices.Concat(rows, goalRows(configured.Goals, report), regionRows(configured.Regions, report), groupRows(report))
	}
	rows = append(rows, scenarioRows(configured.Regions, all)...)

	table := tabwriter.NewWriter(output, 0, 0, 3, ' ', 0)
	_, err := io.WriteString(table, strings.Join(rows, "\n")+"\n")
	return errors.Join(err, table.Flush())
}

func goalRows(goals []matchmaking.Goal, report *simulation.Report) []string {
	rows := []string{"GOAL\tMATCHES AT THE IDEAL"}
	for i, goal := range goals {
		ideal := percent(report.IdealByGoal[i], report.Matches)
		rows = append(rows, fmt.Sprintf("%s\t%s", describe(goal), ideal))
	}
	return append(rows, "")
}

func regionRows(regions matchmaking.Regions, report *simulation.Report) []string {
	if len(regions.Names) == 0 {
		return nil
	}
	rows := []string{"REGION\tMATCHES\tMEDIAN LATENCY\t95% UP TO\tMEDIAN GAP IN A MATCH\t95% UP TO"}
	for _, region := range regions.Names {
		rows = append(rows, fmt.Sprintf("%s\t%s", region, latencyCells(report.Latency(region))))
	}
	return append(rows, fmt.Sprintf("Any\t%s", latencyCells(report.Latency(regions.Names...))), "")
}

func groupRows(report *simulation.Report) []string {
	rows := []string{"GROUP OF\tPLAYERS\tAVERAGE WAIT\t95% WAIT UP TO\tNEVER MATCHED"}
	for _, size := range report.GroupSizes() {
		wait := report.Wait(size)
		rows = append(rows, fmt.Sprintf("%d\t%d\t%s", size, wait.Players, waitCells(wait)))
	}
	everyone := report.Wait(report.GroupSizes()...)
	return append(rows, fmt.Sprintf("Any\t%d\t%s", everyone.Players, waitCells(everyone)), "")
}

func scenarioRows(regions matchmaking.Regions, all []*scenario) []string {
	rows := []string{"WHAT IF\tMATCHES WITH EVERY IDEAL\tAVERAGE WAIT\t95% WAIT UP TO\tNEVER MATCHED\t95% LATENCY UP TO"}
	for _, scenario := range all {
		if scenario.report == nil {
			rows = append(rows, scenario.name+"\tnot finished in time")
			continue
		}
		report := scenario.report
		ideal := percent(report.IdealMatches, report.Matches)
		wait := waitCells(report.Wait(report.GroupSizes()...))
		latency := "-"
		if reached := report.Latency(regions.Names...); reached.Matches > 0 {
			latency = fmt.Sprintf("%d ms", reached.Highest)
		}
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%s", scenario.name, ideal, wait, latency))
	}
	return rows
}

func latencyCells(latency simulation.Latency) string {
	if latency.Matches == 0 {
		return "0\t-\t-\t-\t-"
	}
	return fmt.Sprintf("%d\t%d ms\t%d ms\t%d ms\t%d ms", latency.Matches, latency.Median, latency.Highest, latency.MedianGap, latency.HighestGap)
}

func waitCells(wait simulation.Wait) string {
	average, longest := "-", "-"
	if wait.NeverMatched < wait.Players {
		average, longest = wait.Average.Round(time.Second).String(), wait.Longest.Round(time.Second).String()
	}
	return average + "\t" + longest + "\t" + percent(wait.NeverMatched, wait.Players)
}

func percent(part, total int) string {
	if total == 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f%%", 100*float64(part)/float64(total))
}
